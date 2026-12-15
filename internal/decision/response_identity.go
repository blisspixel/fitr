package decision

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"time"

	"github.com/blisspixel/fitr/internal/strictjson"
)

// ResponseIdentitySchema is the derived report for evaluating a response-bound
// provider model version against a previously qualified version.
const (
	ResponseIdentitySchema        = "fitr.response-identity-requalification.v1"
	ResponseIdentityScope         = "response_and_lane_only"
	ResponseIdentityStateEligible = "eligible"
	ResponseIdentityStateStale    = "stale"
	ResponseIdentityStateUnres    = "unresolved"
	ReportedIdentityObserved      = "observed"
	ReportedIdentityMissing       = "missing"
	ReportedModelVersionField     = "reported_model_version"
	maxResponseEnvelopeBytes      = 64 << 10
)

// RouteAnnouncement records dated provider route documentation for an alias.
// A route announcement may justify a recheck; it is never a measured weight
// digest and never fills a missing response-bound reported model version.
type RouteAnnouncement struct {
	Alias            string `json:"alias"`
	Dated            string `json:"dated"`
	DocumentedTarget string `json:"documented_target"`
	Source           string `json:"source"`
}

// ResponseModelIdentity keeps the requested alias, response-bound reported
// version (such as GenerateContentResponse.modelVersion and responseId), and
// dated provider route documentation strictly distinct.
type ResponseModelIdentity struct {
	RequestedAlias       string             `json:"requested_alias"`
	Lane                 string             `json:"lane"`
	ResponseID           string             `json:"response_id"`
	ReportedModelVersion string             `json:"model_version,omitempty"`
	HTTPStatus           int                `json:"http_status"`
	RouteDoc             *RouteAnnouncement `json:"route_doc,omitempty"`
}

// ResponseIdentityInput is the offline evaluation input for one successful
// response envelope on a requested model alias.
type ResponseIdentityInput struct {
	PriorQualifiedVersion string
	PriorHistoricalPass   bool
	PriorIdentity         InstallationIdentity
	CurrentIdentity       InstallationIdentity
	FreshnessValid        bool
	Claims                []RequalificationClaimInput
	Response              ResponseModelIdentity
}

// ResponseIdentityReport is the derived qualification evaluation for one
// response and lane. It never implies every request on the alias reached the
// observed model version, never treats a provider version as a weight digest,
// and never erases the historical pass.
type ResponseIdentityReport struct {
	Schema                   string                `json:"schema"`
	RequestedAlias           string                `json:"requested_alias"`
	Lane                     string                `json:"lane"`
	ResponseID               string                `json:"response_id"`
	Scope                    string                `json:"scope"`
	ReportedModelVersion     string                `json:"reported_model_version,omitempty"`
	ReportedIdentityState    string                `json:"reported_identity_state"`
	RouteDoc                 *RouteAnnouncement    `json:"route_doc,omitempty"`
	RouteDocJustifiesRecheck bool                  `json:"route_doc_justifies_recheck,omitempty"`
	HistoricalPassPreserved  bool                  `json:"historical_pass_preserved"`
	IsWeightDigest           bool                  `json:"is_weight_digest"`
	CurrentState             string                `json:"current_state"`
	Reason                   string                `json:"reason"`
	Requalification          RequalificationReport `json:"requalification"`
}

type rawResponseEnvelope struct {
	RequestedAlias string             `json:"requested_alias"`
	Lane           string             `json:"lane"`
	HTTPStatus     int                `json:"http_status"`
	ResponseID     string             `json:"responseId"`
	ModelVersion   string             `json:"modelVersion,omitempty"`
	RouteDoc       *RouteAnnouncement `json:"route_doc,omitempty"`
}

// DecodeResponseEnvelope decodes a bounded synthetic provider response
// envelope strictly, rejecting duplicate keys, unknown fields, and control
// characters. Missing modelVersion stays empty (never guessed or copied from
// requested_alias or route_doc).
func DecodeResponseEnvelope(data []byte) (ResponseModelIdentity, error) {
	if len(data) == 0 || len(data) > maxResponseEnvelopeBytes {
		return ResponseModelIdentity{}, errors.New("response envelope is empty or exceeds byte bound")
	}
	if err := strictjson.Validate(data); err != nil {
		return ResponseModelIdentity{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var env rawResponseEnvelope
	if err := decoder.Decode(&env); err != nil {
		return ResponseModelIdentity{}, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return ResponseModelIdentity{}, errors.New("response envelope has trailing JSON")
		}
		return ResponseModelIdentity{}, err
	}
	out := ResponseModelIdentity{
		RequestedAlias:       env.RequestedAlias,
		Lane:                 env.Lane,
		ResponseID:           env.ResponseID,
		ReportedModelVersion: env.ModelVersion,
		HTTPStatus:           env.HTTPStatus,
		RouteDoc:             env.RouteDoc,
	}
	if err := validateResponseModelIdentity(out); err != nil {
		return ResponseModelIdentity{}, err
	}
	return out, nil
}

func validateResponseModelIdentity(r ResponseModelIdentity) error {
	if r.RequestedAlias == "" || !plainRequalifyText(r.RequestedAlias) {
		return errors.New("requested_alias is empty or not plain text")
	}
	if r.Lane == "" || !plainRequalifyText(r.Lane) {
		return errors.New("lane is empty or not plain text")
	}
	if r.ResponseID == "" || !plainRequalifyText(r.ResponseID) {
		return errors.New("response_id is empty or not plain text")
	}
	if r.ReportedModelVersion != "" && !plainRequalifyText(r.ReportedModelVersion) {
		return errors.New("reported model_version is not plain text")
	}
	if r.HTTPStatus < http.StatusOK || r.HTTPStatus >= 600 {
		return errors.New("http_status is outside valid HTTP status range")
	}
	if r.RouteDoc != nil {
		if err := validateRouteAnnouncement(*r.RouteDoc); err != nil {
			return err
		}
	}
	return nil
}

func validateRouteAnnouncement(doc RouteAnnouncement) error {
	if doc.Alias == "" || !plainRequalifyText(doc.Alias) ||
		doc.DocumentedTarget == "" || !plainRequalifyText(doc.DocumentedTarget) ||
		doc.Source == "" || !plainRequalifyText(doc.Source) {
		return errors.New("route_doc fields must be non-empty plain text")
	}
	parsed, err := time.Parse(time.DateOnly, doc.Dated)
	if err != nil || parsed.Format(time.DateOnly) != doc.Dated {
		return errors.New("route_doc dated field must be YYYY-MM-DD")
	}
	return nil
}

// EvaluateResponseModelIdentity compares a response-bound reported model
// version against a previously qualified version while keeping the requested
// alias, reported version, and dated route documentation strictly distinct.
// It makes zero network calls, mutates no state, and preserves the historical
// pass in every case.
func EvaluateResponseModelIdentity(in ResponseIdentityInput) (ResponseIdentityReport, error) {
	if err := validateResponseModelIdentity(in.Response); err != nil {
		return ResponseIdentityReport{}, err
	}
	if in.PriorQualifiedVersion == "" || !plainRequalifyText(in.PriorQualifiedVersion) {
		return ResponseIdentityReport{}, errors.New("prior qualified version is empty or not plain text")
	}
	if len(in.Claims) == 0 {
		return ResponseIdentityReport{}, errors.New("response identity evaluation requires at least one claim")
	}
	report := ResponseIdentityReport{
		Schema:                  ResponseIdentitySchema,
		RequestedAlias:          in.Response.RequestedAlias,
		Lane:                    in.Response.Lane,
		ResponseID:              in.Response.ResponseID,
		Scope:                   ResponseIdentityScope,
		ReportedModelVersion:    in.Response.ReportedModelVersion,
		ReportedIdentityState:   ReportedIdentityMissing,
		RouteDoc:                cloneRouteAnnouncement(in.Response.RouteDoc),
		HistoricalPassPreserved: in.PriorHistoricalPass,
		IsWeightDigest:          false,
	}
	if in.Response.ReportedModelVersion != "" {
		report.ReportedIdentityState = ReportedIdentityObserved
	}
	if in.Response.RouteDoc != nil && in.Response.RouteDoc.Alias == in.Response.RequestedAlias &&
		in.Response.RouteDoc.DocumentedTarget != in.PriorQualifiedVersion {
		report.RouteDocJustifiesRecheck = true
	}

	reqReport := requalifyWithReportedVersion(in)
	report.Requalification = reqReport
	report.CurrentState, report.Reason = classifyResponseIdentityState(in, report, reqReport)
	return report, nil
}

func classifyResponseIdentityState(in ResponseIdentityInput, report ResponseIdentityReport, reqReport RequalificationReport) (string, string) {
	if report.ReportedIdentityState == ReportedIdentityMissing {
		if report.RouteDocJustifiesRecheck {
			return ResponseIdentityStateUnres, "required response-bound model_version is missing; dated route documentation justifies a recheck but does not fill missing response-bound identity"
		}
		return ResponseIdentityStateUnres, "required response-bound model_version is missing from the response envelope; current qualification stays unresolved"
	}
	if in.Response.ReportedModelVersion != in.PriorQualifiedVersion {
		return ResponseIdentityStateStale, "response-bound model_version differs from the previously qualified version; dependent claims are stale and require fresh confirmation"
	}
	if hasRequalifyState(reqReport, RequalifyStale) {
		return ResponseIdentityStateStale, "response-bound model_version matches, but another installation dependency changed"
	}
	if !in.FreshnessValid {
		return ResponseIdentityStateUnres, "response-bound model_version matches, but evidence freshness failed"
	}
	if hasRequalifyState(reqReport, RequalifyUnresolved) {
		return ResponseIdentityStateUnres, "response-bound model_version matches, but another required dependency is unobserved"
	}
	return ResponseIdentityStateEligible, "response-bound model_version, other dependencies, and freshness pass for this response and lane only"
}

func requalifyWithReportedVersion(in ResponseIdentityInput) RequalificationReport {
	out := RequalificationReport{Schema: RequalificationSchema}
	var affected []string
	left := identityFields(in.PriorIdentity)
	right := identityFields(in.CurrentIdentity)
	left[ReportedModelVersionField] = IdentityFact{State: FactObserved, Value: in.PriorQualifiedVersion}
	if in.Response.ReportedModelVersion != "" {
		right[ReportedModelVersionField] = IdentityFact{State: FactObserved, Value: in.Response.ReportedModelVersion}
	} else {
		right[ReportedModelVersionField] = IdentityFact{State: FactUnknown}
	}
	for _, claim := range in.Claims {
		classified := classifyWithFieldMaps(left, right, claim)
		out.Claims = append(out.Claims, classified)
		if classified.State != RequalifyValid {
			affected = append(affected, classified.ID)
		}
	}
	if len(affected) > 0 {
		out.Next = &RequalificationAction{
			Code:   RequalifyFreshConfirmation,
			Claims: affected,
			Reason: "fresh confirmation of the claims whose response-bound model identity or installation dependencies changed or are unobserved",
		}
	}
	return out
}

func classifyWithFieldMaps(left, right map[string]IdentityFact, claim RequalificationClaimInput) RequalifiedClaim {
	got := RequalifiedClaim{ID: claim.ID}
	if len(claim.DependsOn) == 0 {
		got.State = RequalifyUnresolved
		got.Unknown = []string{"dependency-coverage"}
		return got
	}
	var changed, unknown []string
	for _, name := range claim.DependsOn {
		priorFact, priorOK := left[name]
		currentFact, currentOK := right[name]
		if !priorOK || !currentOK || !factObserved(priorFact) || !factObserved(currentFact) {
			unknown = addRequalifyName(unknown, name)
			continue
		}
		if priorFact.Value != currentFact.Value {
			changed = addRequalifyName(changed, name)
		}
	}
	sort.Strings(changed)
	sort.Strings(unknown)
	got.Changed = changed
	got.Unknown = unknown
	switch {
	case len(changed) > 0:
		got.State = RequalifyStale
	case len(unknown) > 0:
		got.State = RequalifyUnresolved
	default:
		got.State = RequalifyValid
	}
	return got
}

func hasRequalifyState(rep RequalificationReport, state string) bool {
	for _, claim := range rep.Claims {
		if claim.State == state {
			return true
		}
	}
	return false
}

func cloneRouteAnnouncement(doc *RouteAnnouncement) *RouteAnnouncement {
	if doc == nil {
		return nil
	}
	copied := *doc
	return &copied
}

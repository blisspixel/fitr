package render

import (
	"fmt"
	"html/template"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/blisspixel/fitr/internal/analysis"
	"github.com/blisspixel/fitr/internal/device"
	"github.com/blisspixel/fitr/internal/score"
)

// Artifact is the self-contained shareable result. Opt-in only: it carries an
// allowlisted device view and opaque comparison ID, so it is never written
// unless asked.
type Artifact struct {
	FitrVersion   string
	SchemaVersion int
	Model         string
	StartedAt     string
	Level         string
	Repeats       int
	WallSeconds   float64
	Device        ShareDevice
	DeviceKey     string
	Profile       string
	Scorecard     score.Scorecard
	Meta          Meta
	NextCommand   string
	Contamination []string
	Claims        []string
}

// ShareDevice is an allowlisted hardware view. It deliberately cannot carry a
// hostname, endpoint, local path, or arbitrary environment configuration.
type ShareDevice struct {
	OS              string            `json:"os,omitempty"`
	CPU             string            `json:"cpu,omitempty"`
	GPU             string            `json:"gpu,omitempty"`
	GPUDriver       string            `json:"gpu_driver,omitempty"`
	GPUDriverDate   string            `json:"gpu_driver_date,omitempty"`
	Runtime         string            `json:"runtime,omitempty"`
	InferenceDevice string            `json:"inference_device,omitempty"`
	GPUBackend      string            `json:"gpu_backend,omitempty"`
	RAMGb           float64           `json:"ram_gb,omitempty"`
	Config          map[string]string `json:"config,omitempty"`
}

func NewShareDevice(fp device.Fingerprint) ShareDevice {
	shared := ShareDevice{
		OS: safeShareText(fp.OS), CPU: safeShareText(fp.CPU), RAMGb: fp.RAMGb,
		GPU: safeShareText(fp.GPU), GPUDriver: safeShareText(fp.GPUDriver),
		GPUDriverDate: safeShareText(fp.GPUDriverDate), Runtime: safeShareText(fp.Runtime),
		InferenceDevice: safeShareText(fp.InferenceDevice), GPUBackend: safeShareText(fp.GPUBackend),
		Config: map[string]string{},
	}
	for _, key := range []string{
		"OLLAMA_CONTEXT_LENGTH", "OLLAMA_FLASH_ATTENTION", "OLLAMA_KV_CACHE_TYPE", "OLLAMA_NUM_PARALLEL",
	} {
		if value := safeShareConfig(key, fp.Config[key]); value != "" {
			shared.Config[key] = value
		}
	}
	return shared
}

var (
	shareURIPattern         = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]{1,31}://`)
	shareWindowsPathPattern = regexp.MustCompile(`(?i)(?:^|[\s="'])[A-Z]:[\\/]`)
	shareUnixPathPattern    = regexp.MustCompile(`(?:^|[\s="'])/(?:[^/\s]+/|Users/|home/|tmp/)`)
	shareNetworkPathPattern = regexp.MustCompile(`(?:^|[\s="'])(?:\\\\|//)[^\\/\s]+[\\/]`)
	shareTokenPattern       = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,32}$`)
	shareIntegerPattern     = regexp.MustCompile(`^[0-9]{1,10}$`)
)

func safeShareText(value string) string {
	value = SingleLine(value)
	if shareURIPattern.MatchString(value) || shareWindowsPathPattern.MatchString(value) ||
		shareUnixPathPattern.MatchString(value) || shareNetworkPathPattern.MatchString(value) ||
		strings.HasPrefix(value, "./") ||
		strings.HasPrefix(value, "../") || strings.HasPrefix(value, `.\`) || strings.HasPrefix(value, `..\`) {
		return ""
	}
	runes := []rune(value)
	if len(runes) > 160 {
		value = string(runes[:160])
	}
	return value
}

func safeShareConfig(key, value string) string {
	value = strings.TrimSpace(value)
	switch key {
	case "OLLAMA_CONTEXT_LENGTH", "OLLAMA_NUM_PARALLEL":
		if shareIntegerPattern.MatchString(value) {
			return value
		}
	case "OLLAMA_FLASH_ATTENTION":
		switch strings.ToLower(value) {
		case "0", "1", "false", "true":
			return strings.ToLower(value)
		}
	case "OLLAMA_KV_CACHE_TYPE":
		if shareTokenPattern.MatchString(value) {
			return value
		}
	}
	return ""
}

// NewShareMeta strips local-only identity duplicates from the generic render
// metadata before it becomes part of a shareable artifact. Device identity is
// carried only by the separately allowlisted ShareDevice.
func NewShareMeta(meta Meta) Meta {
	meta.ParamSize = safeShareText(meta.ParamSize)
	meta.Quant = safeShareText(meta.Quant)
	meta.Family = safeShareText(meta.Family)
	meta.Profile = safeShareText(meta.Profile)
	meta.GPU, meta.Driver, meta.Device, meta.SavedPath = "", "", "", ""
	return meta
}

type htmlNeed struct {
	Label, State, Why, Class string
}

type htmlKV struct{ K, V string }

// htmlContextTasks mirrors what the terminal prints for a document-task phase.
// Counts stay counts: the phase is a finite task set at one operating window,
// so a percentage would suggest a rate the evidence does not carry. Prefix is
// the sentence the analysis supports, including the sentence explaining why
// there is no prefix, so the export never shows a suppressed prefix as zero.
type htmlContextTasks struct {
	Window           string
	Tiers            []htmlContextTier
	Prefix           string
	PrefixSuppressed bool
	Descriptive      bool
}

type htmlContextTier struct {
	Payload string
	Outcome string
	Detail  string
}

// htmlTokenAccount mirrors the terminal token receipt. The sentences are the
// analysis projection, so the export cannot describe the receipt differently
// or turn a byte prefix into a usable-input target.
type htmlTokenAccount struct {
	Rows         []htmlKV
	Reason, Free string
	Next         string
}

type htmlData struct {
	CSS                 template.CSS
	Title               string
	Model               string
	SizeLine            string
	UseFor              string
	UseForClass         string
	Mark                template.HTML
	Profile             string
	Uncalibrated        bool
	DeviceKey           string
	OS                  string
	CPU                 string
	RAM                 string
	GPU                 string
	Driver              string
	Runtime             string
	Inference           string
	GPUBackend          string
	NumCtx              string
	Config              []htmlKV
	Needs               []htmlNeed
	Gaps                []htmlNeed
	QualityNote         string
	TrialLines          []string
	PromptRendering     string
	EvidenceGaps        []htmlKV
	Diagnoses           []htmlKV
	Artifact            string
	Decode              string
	Prefill             string
	TTFT                string
	TTFTLabel           string
	RuntimeUnloadedTTFT string
	RuntimeLoad         string
	LoadedCacheHitTTFT  string
	Resident            string
	CapacityFacts       []htmlKV
	Claims              []string
	ContextTasks        *htmlContextTasks
	TokenAccount        *htmlTokenAccount
	TokenConditions     *htmlTokenAccount
	Reasoning           *htmlTelemetrySection
	PowerThermal        *htmlTelemetrySection
	Accelerator         string
	NonAccelerator      string
	PlacementNote       string
	RepeatsWarn         bool
	Contamination       []string
	StartedAt           string
	Level               string
	Schema              int
	Version             string
	Wall                string
	Next                string
}

var scorecardStyles = template.CSS(mustScorecardCSS())

var artifactTmpl = template.Must(template.New("artifact").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="dark light">
<title>{{.Title}}</title>
<style>{{.CSS}}</style>
</head>
<body>
<main>
<h1>{{.Model}}</h1>
<p class="sub">{{.SizeLine}} · profile {{.Profile}}{{if .Uncalibrated}} (uncalibrated){{end}}{{if .Wall}} · {{.Wall}}{{end}}</p>
{{if .Artifact}}<p class="sub">{{.Artifact}}</p>{{end}}
{{if .UseForClass}}<p class="{{.UseForClass}}">{{.UseFor}}</p>{{else}}<p>{{.UseFor}}</p>{{end}}

<div class="banner"><strong>A number without its device is meaningless.</strong>
Do not rank this result against a different device/config ID. Change the GPU, driver, runtime, KV dtype, or request context and these numbers are void.</div>

<h2>Device and configuration</h2>
<table>
<tr><th class="k">opaque ID</th><td>{{.DeviceKey}}</td></tr>
<tr><th class="k">os</th><td>{{.OS}}</td></tr>
<tr><th class="k">cpu</th><td>{{.CPU}}</td></tr>
<tr><th class="k">ram</th><td>{{.RAM}}</td></tr>
<tr><th class="k">gpu</th><td>{{.GPU}}</td></tr>
<tr><th class="k">driver</th><td>{{.Driver}}</td></tr>
<tr><th class="k">runtime</th><td>{{.Runtime}}</td></tr>
<tr><th class="k">placement</th><td>{{.Inference}}</td></tr>
{{if .GPUBackend}}<tr><th class="k">gpu backend</th><td>{{.GPUBackend}}</td></tr>{{end}}
{{if .NumCtx}}<tr><th class="k">num_ctx</th><td>{{.NumCtx}}</td></tr>{{end}}
{{range .Config}}<tr><th class="k">{{.K}}</th><td>{{.V}}</td></tr>{{end}}
</table>

{{if .TrialLines}}<h2>Recorded trials (descriptive only)</h2>
<ul>{{range .TrialLines}}<li>{{.}}</li>{{end}}</ul>
{{if .PromptRendering}}<p class="sub">prompt rendering: {{.PromptRendering}}</p>{{end}}{{end}}
{{if .QualityNote}}<p class="warn">{{.QualityNote}}</p>{{end}}
<h2>Needs</h2>
<table>
{{range .Needs}}
<tr><th class="{{.Class}}">{{.State}}</th><td>{{.Label}} - {{.Why}}</td></tr>
{{end}}
</table>

{{if .Gaps}}
<h2>Not measured</h2>
<table>
{{range .Gaps}}
<tr><th class="{{.Class}}">{{.State}}</th><td>{{.Label}} - {{.Why}}</td></tr>
{{end}}
</table>
{{end}}

{{if .EvidenceGaps}}
<h2>Evidence limits</h2>
<table>
{{range .EvidenceGaps}}
<tr><th class="k">{{.K}}</th><td>{{.V}}</td></tr>
{{end}}
</table>
{{end}}

{{if .Diagnoses}}
<h2>Diagnoses</h2>
<table>
{{range .Diagnoses}}
<tr><th class="k">{{.K}}</th><td>{{.V}}</td></tr>
{{end}}
</table>
{{end}}

{{if or .Decode .Prefill .TTFT .RuntimeUnloadedTTFT .RuntimeLoad .LoadedCacheHitTTFT}}
<h2>Performance</h2>
<table>
{{if .Decode}}<tr><th class="k">decode</th><td>{{.Decode}}</td></tr>{{end}}
{{if .Prefill}}<tr><th class="k">prefill</th><td>{{.Prefill}}</td></tr>{{end}}
{{if .TTFT}}<tr><th class="k">{{.TTFTLabel}}</th><td>{{.TTFT}}</td></tr>{{end}}
{{if .LoadedCacheHitTTFT}}<tr><th class="k">loaded cache-hit TTFT</th><td>{{.LoadedCacheHitTTFT}}</td></tr>{{end}}
{{if .RuntimeUnloadedTTFT}}<tr><th class="k">runtime-unloaded TTFT</th><td>{{.RuntimeUnloadedTTFT}}</td></tr>{{end}}
{{if .RuntimeLoad}}<tr><th class="k">runtime load</th><td>{{.RuntimeLoad}}</td></tr>{{end}}
</table>
{{end}}

{{if or .Resident .CapacityFacts}}
<h2>Capacity</h2>
<table>
{{range .CapacityFacts}}<tr><th class="k">{{.K}}</th><td>{{.V}}</td></tr>{{end}}
{{if .Resident}}
<tr><th class="k">resident</th><td>{{.Resident}}</td></tr>
{{if .Accelerator}}<tr><th class="k">runtime-attributed accelerator</th><td>{{.Accelerator}}</td></tr>{{end}}
{{if .NonAccelerator}}<tr><th class="k">non-accelerator</th><td>{{.NonAccelerator}}</td></tr>{{end}}
{{end}}
</table>
{{if .PlacementNote}}<p class="sub">{{.PlacementNote}}</p>{{end}}
{{end}}

{{with .ContextTasks}}
<h2>Context tasks</h2>
<table>
<tr><th class="k">window</th><td>{{.Window}}</td></tr>
{{range .Tiers}}<tr><th class="k">{{.Payload}}</th><td>{{.Outcome}} - {{.Detail}}</td></tr>{{end}}
</table>
{{if .PrefixSuppressed}}<p class="warn">{{.Prefix}}</p>{{else}}<p class="sub">{{.Prefix}}</p>{{end}}
{{if .Descriptive}}<p class="warn">Descriptive only: this record cannot claim a verified prefix for the current artifact.</p>{{end}}
{{end}}

{{with .TokenAccount}}
<h2>Token account</h2>
<table>
{{range .Rows}}<tr><th class="k">{{.K}}</th><td>{{.V}}</td></tr>{{end}}
</table>
<p class="sub">{{.Reason}}</p>
<p class="sub">{{.Free}}</p>
<p class="sub">{{.Next}}</p>
{{end}}

{{with .TokenConditions}}
<h2>Token conditions</h2>
<table>
{{range .Rows}}<tr><th class="k">{{.K}}</th><td>{{.V}}</td></tr>{{end}}
</table>
<p class="sub">{{.Reason}}</p>
<p class="sub">{{.Next}}</p>
{{end}}

{{with .Reasoning}}
<h2>Reasoning</h2>
<table>
{{range .Rows}}<tr><th class="k">{{.K}}</th><td>{{.V}}</td></tr>{{end}}
</table>
<p class="sub">{{.Note}}</p>
{{end}}

{{with .PowerThermal}}
<h2>Power and thermal</h2>
<table>
{{range .Rows}}<tr><th class="k">{{.K}}</th><td>{{.V}}</td></tr>{{end}}
</table>
<p class="sub">{{.Note}}</p>
{{end}}

{{if .RepeatsWarn}}
<p class="warn">Single-sample run - one trial cannot establish a stable rate; re-run with -k 3 before comparing a close result.</p>
{{end}}

{{if .Contamination}}
<p class="warn">Timings may be contaminated; still resident: {{range $i, $m := .Contamination}}{{if $i}}, {{end}}{{$m}}{{end}}</p>
{{end}}

{{if .Next}}
<p class="sub">next {{.Next}}</p>
{{end}}
{{if .Claims}}
<h2>Workload claims</h2>
<ul>
{{range .Claims}}<li>{{.}}</li>{{end}}
</ul>
{{end}}
<footer>
<p><button type="button" data-theme-choice="dark">Dark</button><button type="button" data-theme-choice="light">Light</button><button type="button" data-theme-choice="system">System</button></p>
<span class="mark">{{.Mark}}</span>fitr {{.Version}} scorecard · schema {{.Schema}} · {{.Level}} · {{.StartedAt}}<br>
Written only because you asked (fitr export / fitr run --html). Never uploaded. Contains an opaque device ID and allowlisted comparison configuration.
</footer>
</main>
` + scorecardThemeScript + `
</body>
</html>
`))

// WriteHTML writes a self-contained scorecard. Every string from the result
// is HTML-escaped by the template; raw model output is not accepted on
// Artifact and so cannot leak into the page.
func WriteHTML(w io.Writer, a Artifact) error {
	return artifactTmpl.Execute(w, htmlDataFrom(a))
}

func (d *htmlData) setTaskResults(a Artifact) {
	d.Needs, d.Gaps, d.QualityNote = htmlNeeds(a.Scorecard)
	var scored bool
	d.TrialLines, scored = trialLines(a.Meta.Analysis)
	d.PromptRendering = promptRenderingLine(a.Meta.Analysis)
	if scored {
		d.QualityNote = ""
	}
}

func htmlDataFrom(a Artifact) htmlData {
	g := glyphs{" | ", "-", "+/-", "..."}
	a.Meta = resolvedMeta(a.Meta)
	d := baseHTMLData(a)
	d.NumCtx = htmlContext(a.Meta)
	d.RAM = htmlKnown(htmlRAM(a.Device.RAMGb))
	d.SizeLine = htmlSizeLine(a.Meta)
	if a.WallSeconds > 0 {
		d.Wall = fmt.Sprintf("%.0fs", a.WallSeconds)
	}
	d.Config = htmlConfig(a.Device)
	d.setTaskResults(a)
	if a.Meta.Analysis != nil {
		d.TTFTLabel = analysis.TTFTLabel(a.Meta.Analysis.Performance.TTFTSeconds)
		for _, gap := range a.Meta.Analysis.Gaps {
			d.EvidenceGaps = append(d.EvidenceGaps, htmlKV{K: analysis.GapLabel(gap.Code), V: gap.Message})
		}
		d.Artifact = htmlArtifactIdentity(a.Meta.Analysis.Artifact)
		for _, diagnosis := range a.Meta.Analysis.Diagnoses {
			d.Diagnoses = append(d.Diagnoses, htmlDiagnosis(diagnosis, a.Model))
		}
		d.RuntimeUnloadedTTFT = htmlAnalysisObservation(
			a.Meta.Analysis.Performance.RuntimeUnloadedTTFTSeconds, g)
		d.RuntimeLoad = htmlAnalysisObservation(a.Meta.Analysis.Performance.RuntimeLoadSeconds, g)
		d.LoadedCacheHitTTFT = htmlAnalysisObservation(
			a.Meta.Analysis.Performance.LoadedCacheHitTTFTSeconds, g)
		if placement := a.Meta.Analysis.Capacity.Placement; placement != nil {
			const gib = 1024 * 1024 * 1024
			d.Accelerator = fmt.Sprintf("%.2f GB (%.1f%% of runtime allocation)",
				float64(placement.AcceleratorBytes)/gib, placement.AcceleratorPercent)
			d.NonAccelerator = fmt.Sprintf("%.2f GB (derived remainder)",
				float64(placement.NonAcceleratorBytes)/gib)
			d.PlacementNote = placement.Boundary
			if placement.Status == analysis.StatusDescriptiveOnly {
				d.PlacementNote = "Descriptive only; source " +
					analysis.AcquisitionLabel(placement.Acquisition) + ". " + placement.Boundary
			}
		}
		d.CapacityFacts = htmlCapacityFacts(a.Meta.Analysis.Capacity)
		d.ContextTasks = htmlContextTasksFrom(a.Meta.Analysis.ContextTasks)
		setHTMLTokenReceipts(&d, a.Meta.Analysis)
	}
	d.Claims = append([]string(nil), a.Claims...)
	d.Decode, d.Prefill, d.TTFT = htmlPerformance(a.Meta, g)
	d.Resident = htmlCapacity(a.Meta)
	if a.Meta.Analysis != nil {
		d.Decode = htmlDescriptive(d.Decode, a.Meta.Analysis.Performance.DecodeTPS)
		d.Prefill = htmlDescriptive(d.Prefill, a.Meta.Analysis.Performance.PrefillTPS)
		d.TTFT = htmlDescriptive(d.TTFT, a.Meta.Analysis.Performance.TTFTSeconds)
		if resident := a.Meta.Analysis.Capacity.Resident; d.Resident != "" && resident != nil &&
			resident.Status == analysis.StatusDescriptiveOnly {
			d.Resident += "; descriptive only; source " + analysis.AcquisitionLabel(resident.Acquisition)
		}
	}
	return d
}

// htmlContextTasksFrom projects the document-task phase for export. The
// wording comes from the same helpers the terminal uses, so the two surfaces
// cannot describe one phase differently. Nothing here is recomputed: the
// counts are the ones the record re-derived from its own observations.
func htmlContextTasksFrom(tasks *analysis.ContextTasks) *htmlContextTasks {
	if tasks == nil {
		return nil
	}
	note, suppressed := analysis.ContextTaskPrefixNote(tasks)
	out := &htmlContextTasks{
		Window: fmt.Sprintf("%d tokens, reserve %d", tasks.OperatingWindow, tasks.OutputReserve),
		Prefix: note, PrefixSuppressed: suppressed,
		Descriptive: tasks.Status == analysis.StatusDescriptiveOnly,
	}
	for _, tier := range tasks.Tiers {
		out.Tiers = append(out.Tiers, htmlContextTier{
			Payload: analysis.PayloadBytesLabel(tier.PayloadUTF8Bytes),
			Outcome: SingleLine(tier.Outcome),
			Detail:  analysis.ContextTierDetail(tier),
		})
	}
	return out
}

func htmlCapacityFacts(capacity analysis.Capacity) []htmlKV {
	var facts []htmlKV
	if note := processFootprintNote(&capacity); note != "" {
		facts = append(facts, htmlKV{K: "sampling", V: note})
	}
	if capacity.PagingReason != "" {
		facts = append(facts, htmlKV{K: "memory pressure", V: capacity.PagingReason})
	}
	if policy := capacity.Policy; policy != nil {
		facts = append(facts, htmlKV{K: "resource domain", V: strings.ReplaceAll(policy.ResourceDomain, "_", " ")})
		facts = appendHTMLBytes(facts, "addressable", policy.AddressableBytes, policy.AddressableSource)
		availableSource := policy.CurrentAvailableSource
		if policy.CurrentAvailableAt != "" {
			availableSource += "; observed " + policy.CurrentAvailableAt
		}
		facts = appendHTMLBytes(facts, "available now", policy.CurrentAvailableBytes, availableSource)
		facts = appendHTMLBytes(facts, "container headroom", policy.ContainerHeadroomBytes, policy.ContainerSource)
		facts = appendHTMLBytes(facts, "operator reserve", policy.OperatorReserveBytes, "")
		if policy.UsableBudgetBytes != nil {
			facts = appendHTMLBytes(facts, "safe budget", policy.UsableBudgetBytes,
				policy.Formula+"; swap "+policy.SwapPolicy)
		} else {
			facts = append(facts, htmlKV{K: "safe budget", V: "unresolved; no operator budget or reserve; swap " + policy.SwapPolicy})
		}
	}
	if prediction := capacity.Prediction; prediction != nil && prediction.KnownComponentBytes != nil {
		value := fmt.Sprintf("%.2f GiB at requested %s; component projection only",
			float64(*prediction.KnownComponentBytes)/(1024*1024*1024),
			residentContextLabel(prediction.RequestedContext))
		if len(prediction.Excluded) > 0 {
			value += "; excludes " + strings.Join(prediction.Excluded, "; ")
		}
		facts = append(facts, htmlKV{K: "pre-load components", V: value})
	}
	if budget := capacity.Budget; budget != nil && budget.State != analysis.CapacityBudgetUnresolved &&
		budget.HeadroomBytes != nil {
		label := "FIT"
		if budget.State == analysis.CapacityBudgetExceeded {
			label = "EXCEEDED"
		}
		facts = append(facts, htmlKV{K: "safe-budget result", V: fmt.Sprintf("%s; headroom %+.2f GiB",
			label, float64(*budget.HeadroomBytes)/(1024*1024*1024))})
	}
	return facts
}

func safeShareCapacitySource(source string) string {
	source = SingleLine(source)
	if shareURIPattern.MatchString(source) || shareWindowsPathPattern.MatchString(source) ||
		shareNetworkPathPattern.MatchString(source) ||
		strings.Contains(source, "/Users/") || strings.Contains(source, "/home/") ||
		strings.HasPrefix(source, "./") || strings.HasPrefix(source, "../") ||
		strings.HasPrefix(source, `.\`) || strings.HasPrefix(source, `..\`) {
		return ""
	}
	runes := []rune(source)
	if len(runes) > 160 {
		source = string(runes[:160])
	}
	return source
}

func appendHTMLBytes(facts []htmlKV, label string, value *int64, source string) []htmlKV {
	if value == nil {
		return facts
	}
	text := fmt.Sprintf("%.2f GiB", float64(*value)/(1024*1024*1024))
	if source = safeShareCapacitySource(source); source != "" {
		text += " (" + source + ")"
	}
	return append(facts, htmlKV{K: label, V: text})
}

func htmlAnalysisObservation(observation analysis.PerformanceObservation, g glyphs) string {
	if observation.Estimate == nil {
		return ""
	}
	sd := 0.0
	if observation.SD != nil {
		sd = *observation.SD
	}
	value := stat(*observation.Estimate, sd, observation.SampleCount, g) + " s"
	if observation.Min != nil && observation.Max != nil && *observation.Max > *observation.Min {
		value += fmt.Sprintf("; min %.2f, max %.2f", *observation.Min, *observation.Max)
	}
	return htmlDescriptive(value, observation)
}

func htmlArtifactIdentity(artifact analysis.ArtifactIdentity) string {
	digest := analysis.ShortDigest(artifact.Digest)
	if digest == "" {
		return ""
	}
	line := "artifact sha256:" + digest
	if artifact.SizeBytes > 0 {
		line += fmt.Sprintf(" · %.1f GB file", float64(artifact.SizeBytes)/(1024*1024*1024))
	}
	if artifact.Quant != "" {
		line += " · quant " + artifact.Quant + " is a recipe label, not identity"
	}
	return line
}

func htmlDiagnosis(diagnosis analysis.Diagnosis, model string) htmlKV {
	presented := analysis.PresentDiagnosis(diagnosis)
	value := presented.Headline
	if len(presented.Missing) > 0 {
		value += "; missing " + strings.Join(presented.Missing, ", ")
	}
	if len(presented.Contradictions) > 0 {
		value += "; contradicted by " + strings.Join(presented.Contradictions, ", ")
	}
	if len(presented.NextArgv) > 0 {
		value += "; next experiment " + analysis.FormatArgv(presented.NextArgv, model)
	}
	return htmlKV{K: presented.Support + " · " + presented.Label, V: value}
}

func htmlDescriptive(value string, observation analysis.PerformanceObservation) string {
	if value == "" || observation.Status != analysis.StatusDescriptiveOnly {
		return value
	}
	return value + "; descriptive only; source " + analysis.AcquisitionLabel(observation.Acquisition)
}

func baseHTMLData(a Artifact) htmlData {
	useFor := UseForLabel(a.Scorecard.UseFor)
	if a.Meta.Calibration {
		useFor = "calibration evidence only - not a standalone product verdict"
	}
	return htmlData{
		CSS:           scorecardStyles,
		Title:         "fitr · " + a.Model,
		Model:         a.Model,
		UseFor:        useFor,
		UseForClass:   htmlUseForClass(useFor, a.Meta.Calibration),
		Mark:          template.HTML(scorecardMark),
		Profile:       htmlKnown(a.Profile),
		TTFTLabel:     "TTFT",
		Uncalibrated:  a.Profile == "default",
		DeviceKey:     htmlKnown(a.DeviceKey),
		OS:            htmlKnown(a.Device.OS),
		CPU:           htmlKnown(a.Device.CPU),
		GPU:           htmlKnown(a.Device.GPU),
		Driver:        htmlKnown(strings.TrimSpace(a.Device.GPUDriver + " " + a.Device.GPUDriverDate)),
		Runtime:       htmlKnown(a.Device.Runtime),
		Inference:     htmlKnown(a.Device.InferenceDevice),
		GPUBackend:    a.Device.GPUBackend,
		Contamination: a.Contamination,
		StartedAt:     a.StartedAt,
		Level:         a.Level,
		Schema:        a.SchemaVersion,
		Version:       a.FitrVersion,
		RepeatsWarn:   a.Meta.Repeats > 0 && a.Meta.Repeats < 3,
		Next:          a.NextCommand,
	}
}

func htmlContext(meta Meta) string {
	base := htmlContextWindow(meta)
	if meta.ServingLoop == "" {
		return base
	}
	if base == "" {
		return meta.ServingLoop
	}
	return base + "; " + meta.ServingLoop
}

func htmlContextWindow(meta Meta) string {
	if meta.NumCtx <= 0 {
		return ""
	}
	switch {
	case meta.EffectiveCtx > 0 && meta.EffectiveCtx != meta.NumCtx:
		return fmt.Sprintf("%d requested, %d effective (%s)", meta.NumCtx,
			meta.EffectiveCtx, meta.ContextState)
	case meta.EffectiveCtx > 0:
		return fmt.Sprintf("%d effective (%s)", meta.EffectiveCtx, meta.ContextState)
	case meta.ContextState != "":
		return fmt.Sprintf("%d requested, effective %s", meta.NumCtx, meta.ContextState)
	default:
		return strconv.Itoa(meta.NumCtx)
	}
}

func htmlKnown(value string) string {
	if strings.TrimSpace(value) == "" {
		return "unknown"
	}
	return value
}

func htmlUseForClass(text string, calibration bool) string {
	switch UseForTone(text, calibration) {
	case UseForPass:
		return "pass"
	case UseForWarn:
		return "warn"
	default:
		return ""
	}
}

func htmlRAM(ramGB float64) string {
	if ramGB <= 0 {
		return ""
	}
	return fmt.Sprintf("%.1f GB", ramGB)
}

func htmlSizeLine(meta Meta) string {
	var size []string
	if meta.ParamSize != "" {
		size = append(size, meta.ParamSize)
	}
	if meta.Quant != "" {
		size = append(size, meta.Quant)
	}
	if meta.Family != "" {
		size = append(size, meta.Family)
	}
	return strings.Join(size, "  ")
}

func htmlConfig(fingerprint ShareDevice) []htmlKV {
	var config []htmlKV
	for _, k := range []string{
		"OLLAMA_CONTEXT_LENGTH", "OLLAMA_FLASH_ATTENTION", "OLLAMA_KV_CACHE_TYPE", "OLLAMA_NUM_PARALLEL",
	} {
		v := fingerprint.Config[k]
		if v != "" {
			config = append(config, htmlKV{K: k, V: v})
		}
	}
	return config
}

func htmlNeeds(card score.Scorecard) (needs, gaps []htmlNeed, note string) {
	for _, k := range score.SortedNeeds(card.Needs) {
		v, ok := card.Needs[k]
		if !ok {
			continue
		}
		row := htmlNeed{
			Label: score.NeedLabel[k],
			State: string(v.State),
			Why:   PresentVerdictWhy(k, v),
			Class: htmlStateClass(v.State),
		}
		if row.Label == "" {
			row.Label = k
		}
		switch v.State {
		case score.Skip, score.NA:
			gaps = append(gaps, row)
		default:
			needs = append(needs, row)
		}
	}
	if !score.QualityMeasured(card.Needs) {
		note = score.QualityUnmeasuredNote
	}
	return needs, gaps, note
}

func htmlPerformance(meta Meta, g glyphs) (decode, prefill, ttft string) {
	if meta.DecodeN > 0 {
		decode = stat(meta.DecodeMean, meta.DecodeSD, meta.DecodeN, g) + " tok/s"
		if meta.DecodeMin > 0 || meta.DecodeMax > 0 {
			decode += fmt.Sprintf("; min %.2f, max %.2f", meta.DecodeMin, meta.DecodeMax)
		}
	}
	if meta.PrefillN > 0 {
		prefill = stat(meta.PrefillMean, meta.PrefillSD, meta.PrefillN, g) + " tok/s"
	}
	if meta.TTFTN > 0 {
		ttft = stat(meta.TTFTMean, meta.TTFTSD, meta.TTFTN, g) + " s"
	}
	return decode, prefill, ttft
}

func htmlCapacity(meta Meta) string {
	if meta.ResidentGB <= 0 {
		return ""
	}
	return fmt.Sprintf("%.2f GB after requested %s load probe", meta.ResidentGB,
		residentContextLabel(meta.ResidentContext))
}

func htmlStateClass(s score.State) string {
	switch s {
	case score.Pass:
		return "pass"
	case score.Fail:
		return "fail"
	case score.Blocked:
		return "blkd"
	default:
		return "skip"
	}
}

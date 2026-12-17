"""Offline regressions for the acceptance assertions, run with the locked venv."""

import copy
from datetime import datetime, timedelta, timezone
import importlib.util
import json
import shutil
from pathlib import Path
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import AsyncMock, patch

import anyio


SPEC = importlib.util.spec_from_file_location("acceptance", Path(__file__).with_name("mcp_sdk_acceptance.py"))
smoke = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(smoke)


def status_interval():
    return datetime(2026, 9, 5, tzinfo=timezone.utc), datetime(2026, 9, 5, 0, 0, 1, tzinfo=timezone.utc)


class PrivacyTests(unittest.TestCase):
    def test_decoded_windows_unicode_and_nested_text_paths(self):
        private = "C:\\Users\\Jóse\\Private evidence"
        spellings = [private, private.replace("\\", "/"), private.upper()]
        for spelling in spellings:
            for value in [spelling, {"content": [{"type": "text", "text": spelling}]},
                          {"content": [{"type": "text", "text": json.dumps({"detail": spelling})}]},
                          {spelling: "hidden in a key"}]:
                with self.subTest(value=value), self.assertRaises(smoke.AcceptanceError):
                    smoke.validate_redaction(json.loads(json.dumps(value)), [private])

    def test_private_fields_and_deep_json_are_rejected(self):
        for key in ("path", "model", "run_id", "requirement_id"):
            with self.subTest(key=key), self.assertRaises(smoke.AcceptanceError):
                smoke.validate_redaction({"text": json.dumps({key: "anything"})}, [])
        value = "safe"
        for _ in range(34):
            value = [value]
        with self.assertRaises(smoke.AcceptanceError):
            smoke.validate_redaction(value, [])

    def test_fixed_diagnostic_and_sanitized_summary_pass(self):
        smoke.validate_redaction({"content": [{"text": smoke.UNAVAILABLE}], "role": "coding"}, ["private-path"])
        smoke.validate_redaction("{not JSON", ["private-path"])


class PortablePackageTests(unittest.TestCase):
    def test_package_supplies_evidence_root_under_standard_environment(self):
        server = smoke.portable_server()
        self.assertEqual(server["env"], {"FITR_RESULTS": "${PLUGIN_DATA}/results"})

    def test_upstream_schemas_reject_unknown_config_and_bad_manifest(self):
        for value, schema in [
            ({"$schema": "https://agent-plugins.org/schemas/1.0.0/plugin.schema.json", "name": "Bad Name"},
             "agent-plugins-1.0.0-plugin.schema.json"),
            ({"$schema": "https://agent-plugins.org/schemas/1.0.0/mcp.schema.json", "mcpServers": {
                "bad": {"type": "stdio", "command": "fitr", "url": "https://example.invalid"}}},
             "agent-plugins-1.0.0-mcp.schema.json"),
        ]:
            with self.subTest(schema=schema), self.assertRaises(smoke.AcceptanceError):
                smoke.validate_contract(value, schema)

    def test_frozen_schema_hashes_detect_mutation(self):
        smoke.validate_contract_sources()
        with tempfile.TemporaryDirectory() as raw:
            copied = Path(raw)
            for source in smoke.CONTRACTS.iterdir():
                if source.is_file():
                    shutil.copyfile(source, copied / source.name)
            with patch.object(smoke, "CONTRACTS", copied):
                smoke.validate_contract_sources()
                (copied / "mcp-2026-07-28.schema.json").write_text("{}", encoding="utf-8")
                with self.assertRaises(smoke.AcceptanceError):
                    smoke.validate_contract_sources()

    def test_package_environment_overrides_ambient_evidence(self):
        with tempfile.TemporaryDirectory(prefix="fitr-${PLUGIN_ROOT}-") as raw:
            root = Path(raw).resolve()
            with patch.dict(smoke.os.environ, {"FITR_RESULTS": "ambient-secret"}):
                parameters = smoke.plugin_parameters(Path("candidate"), root, root / "results")
            self.assertEqual(parameters.env["FITR_RESULTS"], str(root) + "/results")
            self.assertEqual(parameters.env["PLUGIN_DATA"], str(root))
            self.assertEqual(parameters.env["PLUGIN_ROOT"], str(smoke.PLUGIN.resolve()))
            self.assertEqual(Path(parameters.cwd), smoke.PLUGIN.resolve())
            self.assertIn("${PLUGIN_ROOT}", parameters.env["FITR_RESULTS"])


class EvidenceTests(unittest.TestCase):
    def test_selected_identity_and_stale_state_must_match_cli(self):
        expected = {"revision": "sha256:current", "_selection_status": {
            "role": "coding", "scope": "battery_screening", "state": "stale",
            "lifecycle_digest": "sha256:life", "receipt_sha256": "sha256:receipt",
            "selection": {"spec_sha256": "sha256:original", "expires_at": "2026-09-06T00:00:00Z",
                          "selected": {"attachment": {"evidence_sha256": "sha256:evidence"}}}}}
        actual = {"role": "coding", "revision": "sha256:current", "scope": "battery_screening",
                  "state": "stale", "lifecycle_sha256": "sha256:life", "adoption_authorized": False,
                  "evaluated_at": "2026-09-05T00:00:00Z", "selection": {
                      "receipt_sha256": "sha256:receipt", "revision": "sha256:original",
                      "evidence_sha256": "sha256:evidence", "expires_at": "2026-09-06T00:00:00Z"}}
        smoke.validate_selection_status(actual, expected, *status_interval())
        for field in ("state", "revision", "lifecycle_sha256", "adoption_authorized", "selection"):
            broken = copy.deepcopy(actual)
            broken[field] = "qualified" if field == "state" else True
            with self.subTest(field=field), self.assertRaises(smoke.AcceptanceError):
                smoke.validate_selection_status(broken, expected, *status_interval())
        for field in actual["selection"]:
            broken = copy.deepcopy(actual)
            broken["selection"][field] = "substituted"
            with self.subTest(field=field), self.assertRaises(smoke.AcceptanceError):
                smoke.validate_selection_status(broken, expected, *status_interval())

    def test_unselected_cannot_gain_a_selection(self):
        expected = {"revision": "sha256:current", "_selection_status": {
            "role": "coding", "scope": "battery_screening", "state": "unselected",
            "lifecycle_digest": "sha256:life"}}
        actual = {"role": "coding", "revision": "sha256:current", "scope": "battery_screening",
                  "state": "unselected", "lifecycle_sha256": "sha256:life", "adoption_authorized": False,
                  "evaluated_at": "2026-09-05T00:00:00Z"}
        smoke.validate_selection_status(actual, expected, *status_interval())
        actual["selection"] = {"evidence_sha256": "invented"}
        with self.assertRaises(smoke.AcceptanceError):
            smoke.validate_selection_status(actual, expected, *status_interval())

    def test_status_timestamp_must_be_observed_during_the_actual_call(self):
        expected = {"revision": "sha256:current", "_selection_status": {
            "role": "coding", "scope": "battery_screening", "state": "unselected", "lifecycle_digest": "sha256:life"}}
        actual = {"role": "coding", "revision": "sha256:current", "scope": "battery_screening", "state": "unselected",
                  "lifecycle_sha256": "sha256:life", "adoption_authorized": False, "evaluated_at": "2026-09-05T00:00:00.123456789Z"}
        start, end = status_interval()
        smoke.validate_selection_status(actual, expected, start, end)
        # Two clocks read by two runtimes disagree by more than a serialization
        # precision, so the window is widened by a fixed tolerance. Readings
        # inside it stay acceptable; a replayed or mis-zoned timestamp does not.
        for value in ((start - timedelta(seconds=1)).isoformat(), (end + timedelta(seconds=1)).isoformat()):
            actual["evaluated_at"] = value
            with self.subTest(inside=value):
                smoke.validate_selection_status(actual, expected, start, end)
        for value in ("1900-01-01T00:00:00Z", "2999-01-01T00:00:00Z", "2026-09-05T00:00:00",
                      (start - timedelta(seconds=30)).isoformat(), (end + timedelta(seconds=30)).isoformat()):
            actual["evaluated_at"] = value
            with self.subTest(value=value), self.assertRaises(smoke.AcceptanceError):
                smoke.validate_selection_status(actual, expected, start, end)
        actual["evaluated_at"] = start.isoformat()
        with self.assertRaises(smoke.AcceptanceError):
            smoke.validate_selection_status(actual, expected, end, start)

    def test_preference_bounds_and_lead_must_match_cli(self):
        expected = {"role": "coding", "revision": "sha256:r", "scope": "battery_screening", "state": "lead",
                    "exploration_lead": "sha256:e", "candidates": [{"id": "sha256:e", "state": "eligible",
                    "preference": {"estimate": 0.7, "low": -1e-15, "high": 1 + 1e-15}}]}
        actual = {"role": "coding", "revision": "sha256:r", "scope": "battery_screening", "state": "lead",
                  "exploration_lead": "sha256:e", "adoption_authorized": False, "gap_count": 0,
                  "comparison_ready": False, "candidates": [{"evidence_sha256": "sha256:e", "state": "eligible",
                  "reason_count": 0, "preference": {"estimate": 0.7, "low": 0, "high": 1}}]}
        smoke.validate_review(actual, expected)
        for change in ("lead", "missing_preference", "low", "estimate", "high"):
            broken = copy.deepcopy(actual)
            if change == "lead":
                del broken["exploration_lead"]
            elif change == "missing_preference":
                del broken["candidates"][0]["preference"]
            else:
                broken["candidates"][0]["preference"][change] = 0.4
            with self.subTest(change=change), self.assertRaises(smoke.AcceptanceError):
                smoke.validate_review(broken, expected)

    def test_error_results_cannot_hide_nontext_content(self):
        result = SimpleNamespace(result_type="complete", is_error=True, structured_content=None,
                                 content=[SimpleNamespace(type="text", text=smoke.UNAVAILABLE)])
        smoke.validate_result(result, "", expected_error=True)
        for content in ([], [SimpleNamespace(type="image")], result.content * 2):
            result.content = content
            with self.assertRaises(smoke.AcceptanceError):
                smoke.validate_result(result, "", expected_error=True)

    def test_text_must_equal_structured_result(self):
        data = {"schema": "fitr.mcp.roles.v1", "roles": []}
        result = SimpleNamespace(result_type="complete", is_error=False, structured_content=data,
                                 content=[SimpleNamespace(type="text", text=json.dumps(data))])
        smoke.validate_result(result, data["schema"])
        result.content[0].text = '{"schema":"fitr.mcp.roles.v1","roles":[{}]}'
        with self.assertRaises(smoke.AcceptanceError):
            smoke.validate_result(result, data["schema"])


class ManagedFixtureTests(unittest.TestCase):
    @staticmethod
    def selection_helper(temporary):
        target = temporary / "selection-helper"
        target.write_bytes(b"selection fixture")
        return {smoke.SELECTION_HELPER: (target, smoke.digest_file(target))}

    def test_modified_helper_cannot_populate_a_case(self):
        with tempfile.TemporaryDirectory() as raw:
            temporary = Path(raw)
            helpers = self.selection_helper(temporary)
            helpers[smoke.SELECTION_HELPER][0].write_bytes(b"changed")
            with patch.object(smoke, "run_local", return_value="{}") as command, \
                 self.assertRaisesRegex(smoke.AcceptanceError, "helper changed"):
                smoke.run_fixture(helpers, smoke.SELECTION_HELPER, temporary, temporary / "results", "stale")
            command.assert_not_called()
            self.assertFalse((temporary / "results").exists())

    def test_acceptance_builds_each_helper_once_before_sdk_cases(self):
        version = (smoke.ROOT / "internal/buildinfo/version.txt").read_text().strip()
        built, cases = [], []

        def command(args, environment=None, timeout=30):
            if args == ["candidate", "version"]:
                return "fitr " + version
            self.assertFalse(cases, "fixture compilation ran inside a case")
            self.assertEqual(args[:3], ["go", "build", "-o"])
            self.assertEqual(environment, {"pinned": "build"})
            target = Path(args[3])
            target.write_bytes(b"fixture")
            built.append((Path(args[4]), target))
            return ""

        async def exercise(*args):
            cases.append(args)
            return {}

        with patch.object(smoke, "input_identities", return_value={}), \
             patch.object(smoke, "installed_dependencies", return_value={"mcp": "2.3.0"}), \
             patch.object(smoke, "fixture_environment", return_value={"pinned": "build"}), \
             patch.object(smoke, "run_local", side_effect=command), \
             patch.object(smoke.sys, "addaudithook"), patch.object(smoke, "run_case", new=exercise):
            anyio.run(smoke.accept, Path("candidate"))
        self.assertEqual([item[0] for item in built], [smoke.HELPER, smoke.SELECTION_HELPER])
        self.assertEqual(len(cases), 8)
        for source, target in built:
            self.assertFalse(target.exists(), "temporary helper was left behind")
            self.assertTrue(all(case[4][source][0] == target for case in cases))

    @staticmethod
    def fixture_results(state="qualified"):
        selection = {"spec_sha256": "sha256:original", "points": [], "selected": {
            "model": {"requested": "private-alias", "resolved": "private-model"}, "store_ref": {"schema": "fitr.evidence.store.ref.v1"},
            "runtime_binding": {"kind": "owned_ollama"}}}
        saved = {"state": state, "selection": selection, "receipt_sha256": "sha256:receipt"}
        review = {"revision": "sha256:original" if state == "qualified" else "sha256:changed", "candidates": []}
        return saved, review, copy.deepcopy(saved)

    def test_managed_fixture_requires_same_sealed_selection_from_actual_cli(self):
        for state in ("qualified", "stale"):
            with self.subTest(state=state), tempfile.TemporaryDirectory() as raw:
                temporary = Path(raw)
                saved, review, status = self.fixture_results(state)
                helpers = self.selection_helper(temporary)
                with patch.object(smoke, "run_local", side_effect=[json.dumps(saved), json.dumps(review), json.dumps(status)]) as commands:
                    result = smoke.prepare_selection_fixture(Path("binary"), temporary, temporary / "results", state, helpers)
                self.assertEqual(result["_selection_status"], status)
                command = commands.call_args_list[0]
                self.assertEqual(command.args[0], [str(helpers[smoke.SELECTION_HELPER][0]),
                                                  str(temporary / "results"), str(smoke.FIXTURE), state])
                self.assertEqual(command.kwargs["timeout"], 60)
                self.assertEqual(command.args[1]["FITR_RESULTS"], str(temporary / "results"))
                self.assertEqual(commands.call_args_list[-1].args[0][1:4], ["role", "status", "coding"])

    def test_unbound_managed_fixture_or_cli_substitution_cannot_pass(self):
        for failure in ("store", "runtime", "state", "receipt", "selected", "attachments", "unchanged_revision"):
            saved, review, status = self.fixture_results("stale")
            if failure == "store":
                del saved["selection"]["selected"]["store_ref"]
            elif failure == "runtime":
                del saved["selection"]["selected"]["runtime_binding"]
            elif failure == "state":
                status["state"] = "qualified"
            elif failure == "receipt":
                status["receipt_sha256"] = "substituted"
            elif failure == "selected":
                status["selection"]["spec_sha256"] = "substituted"
            elif failure == "attachments":
                review["candidates"] = [{}]
            else:
                review["revision"] = saved["selection"]["spec_sha256"]
            with self.subTest(failure=failure), tempfile.TemporaryDirectory() as raw:
                temporary = Path(raw)
                with patch.object(smoke, "run_local", side_effect=[json.dumps(saved), json.dumps(review), json.dumps(status)]), self.assertRaises(smoke.AcceptanceError):
                    smoke.prepare_selection_fixture(Path("binary"), temporary, temporary / "results", "stale", self.selection_helper(temporary))

    def test_new_helper_bytes_are_bound_in_receipt_inputs(self):
        with tempfile.TemporaryDirectory() as raw:
            helper = Path(raw) / "helper.go"
            helper.write_text("first", encoding="utf-8")
            with patch.object(smoke, "SELECTION_HELPER", helper):
                first = smoke.input_identities(smoke.HELPER)
                helper.write_text("changed", encoding="utf-8")
                second = smoke.input_identities(smoke.HELPER)
        self.assertNotEqual(first["selection_fixture_helper_sha256"], second["selection_fixture_helper_sha256"])
        self.assertEqual(first["fixture_helper_sha256"], second["fixture_helper_sha256"])


def transcript():
    return [{"direction": "client", "message": {"jsonrpc": "2.0", "id": 1, "method": "server/discover",
             "params": {"_meta": {"io.modelcontextprotocol/protocolVersion": smoke.PROTOCOL,
                                  "io.modelcontextprotocol/clientCapabilities": {}}}}},
            {"direction": "server", "message": {"jsonrpc": "2.0", "id": 1, "result": {
                "resultType": "complete", "supportedVersions": [smoke.PROTOCOL], "capabilities": {"tools": {}},
                "ttlMs": 60000, "cacheScope": "public"}}}]


class ProtocolTests(unittest.TestCase):
    def test_frozen_upstream_schema_rejects_incomplete_discovery(self):
        for field in ("supportedVersions", "capabilities", "ttlMs", "cacheScope"):
            rows = transcript()
            del rows[1]["message"]["result"][field]
            with self.subTest(field=field), self.assertRaises(smoke.AcceptanceError):
                smoke.validate_transcript(rows, [], smoke.PROTOCOL)

    def test_real_discovery_metadata_correlation_and_completion(self):
        smoke.validate_transcript(transcript(), [], smoke.PROTOCOL)
        for problem in ("synthetic", "legacy", "id_type", "metadata", "incomplete", "duplicate"):
            rows = transcript()
            if problem == "synthetic":
                rows[0]["message"]["method"] = "tools/list"
            elif problem == "legacy":
                rows[0]["message"]["method"] = "initialize"
            elif problem == "id_type":
                rows[1]["message"]["id"] = "1"
            elif problem == "metadata":
                rows[0]["message"]["params"]["_meta"]["io.modelcontextprotocol/protocolVersion"] = "2025-11-25"
            elif problem == "incomplete":
                rows[1]["message"]["result"]["resultType"] = "input_required"
            else:
                rows.extend(copy.deepcopy(rows))
            with self.subTest(problem=problem), self.assertRaises(smoke.AcceptanceError):
                smoke.validate_transcript(rows, [], smoke.PROTOCOL)

    def test_default_mode_requires_its_extra_real_discovery(self):
        with self.assertRaises(smoke.AcceptanceError):
            smoke.validate_transcript(transcript(), [], "auto")
        rows = transcript() + transcript()
        rows[2]["message"]["id"] = rows[3]["message"]["id"] = 2
        smoke.validate_transcript(rows, [], "auto")

    def test_stdout_parse_errors_and_transcript_limit_fail(self):
        stream = smoke.RecordedStream(None, "server", [])
        with self.assertRaises(smoke.AcceptanceError):
            stream.record(ValueError("not JSON-RPC"))
        envelope = SimpleNamespace(message=SimpleNamespace(model_dump=lambda **_: {"data": "long"}))
        with patch.object(smoke, "MAX_TRANSCRIPT_BYTES", 1), self.assertRaises(smoke.AcceptanceError):
            stream.record(envelope)


class IsolationTests(unittest.TestCase):
    def test_fixture_toolchain_keeps_counter_files_out_of_evidence(self):
        with tempfile.TemporaryDirectory() as raw:
            temporary = Path(raw).resolve()
            env = smoke.fixture_environment(temporary, temporary / "results")
            mode = smoke.run_local(["go", "env", "GOTELEMETRY"], env, timeout=10)
            self.assertEqual(mode.strip(), "off")
            self.assertFalse(list(temporary.rglob("*.count")))

    def test_fixture_environment_redirects_runtime_paths_preserving_go_build_pins(self):
        build = {"GOCACHE": "D:/build/go", "GOMODCACHE": "D:/build/mod", "GOPATH": "D:/build/path",
                 "GOENV": "off", "GOROOT": "D:/build/sdk"}
        inherited = {"HOME": "ambient-home", "USERPROFILE": "ambient-profile", "GOCACHE": "D:/build/go",
                     "GOTOOLCHAIN": "local", "GOPROXY": "off", "GOSUMDB": "off", "PATH": "required-go-path"}
        observed = []
        def read_build(arguments, environment, **_options):
            observed.append((arguments, dict(environment)))
            return json.dumps(build)
        with patch.dict(smoke.os.environ, inherited, clear=True), patch.object(smoke, "run_local", side_effect=read_build):
            actual = smoke.fixture_environment(Path("private-temp").resolve(), Path("private-results"))
        self.assertEqual(observed, [
            (["go", "env", "-json", *build], inherited),
            (["go", "telemetry", "off"], actual),
        ])
        for key in ("GOTOOLCHAIN", "GOPROXY", "GOSUMDB", "PATH"):
            self.assertEqual(actual[key], inherited[key])
        for key, value in build.items():
            self.assertEqual(actual[key], value)
        for key in ("HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "TEMP", "TMP", "TMPDIR"):
            self.assertEqual(actual[key], str(Path("private-temp").resolve()))
        self.assertEqual(actual["FITR_RESULTS"], "private-results")
        with patch.object(smoke, "run_local", return_value="{}"), self.assertRaises(smoke.AcceptanceError):
            smoke.fixture_environment(Path("private-temp"), Path("private-results"))

    def test_read_only_snapshot_detects_create_change_and_delete(self):
        with tempfile.TemporaryDirectory() as raw:
            root = Path(raw)
            baseline = smoke.snapshot(root)
            target = root / "receipt.json"
            target.write_text("first", encoding="utf-8")
            created = smoke.snapshot(root)
            self.assertNotEqual(baseline, created)
            target.write_text("second", encoding="utf-8")
            self.assertNotEqual(created, smoke.snapshot(root))
            target.unlink()
            self.assertEqual(baseline, smoke.snapshot(root))

    def test_network_guard_and_dependency_pin(self):
        for event in ("socket.connect", "socket.getaddrinfo", "socket.sendto"):
            with self.subTest(event=event), self.assertRaises(smoke.AcceptanceError):
                smoke.deny_network(event, ())
        smoke.deny_network("open", ())
        self.assertEqual(smoke.installed_dependencies()["mcp"], "2.3.0")
        with patch.object(smoke.importlib.metadata, "version", return_value="different"), self.assertRaises(smoke.AcceptanceError):
            smoke.installed_dependencies()

    def test_changed_inputs_cannot_publish_passed_receipt(self):
        version = (smoke.ROOT / "internal/buildinfo/version.txt").read_text().strip()
        with patch.object(smoke, "input_identities", side_effect=[{"binary": "before"}, {"binary": "after"}]), \
             patch.object(smoke, "build_fixture_helpers", return_value={}), \
             patch.object(smoke, "installed_dependencies", return_value={"mcp": "2.3.0"}), \
             patch.object(smoke, "run_local", return_value="fitr " + version), \
             patch.object(smoke.sys, "addaudithook"), patch.object(smoke, "run_case", new=AsyncMock(return_value={})), \
             self.assertRaisesRegex(smoke.AcceptanceError, "inputs changed"):
            anyio.run(smoke.accept, Path("unused-binary"))


if __name__ == "__main__":
    unittest.main()

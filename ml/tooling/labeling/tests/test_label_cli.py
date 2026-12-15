import json

import pytest
from linearml_erp.cli import app
from linearml_erp.core.config import get_settings
from linearml_erp.labeling.projects import PROJECTS
from typer.testing import CliRunner


@pytest.fixture
def label_server(monkeypatch, tmp_path, requests_mock):
    monkeypatch.setenv("LINEAR_ML_LABELING__URL", "http://label-studio.test")
    monkeypatch.setenv("LINEAR_ML_LABELING__API_KEY", "audit-label-token")
    monkeypatch.setenv("LINEAR_ML_DATA_DIR", str(tmp_path))
    get_settings.cache_clear()
    requests_mock.get(
        "http://label-studio.test/api/version", json={"label-studio-os-backend": "1.15.0"}
    )
    requests_mock.get("http://label-studio.test/health", json={"status": "UP"})
    yield requests_mock, tmp_path
    get_settings.cache_clear()


def test_label_init_uses_real_sdk_and_environment_api_token(label_server):
    server, data_dir = label_server
    created = []

    def create_project(request, context):
        created.append(request.json())
        context.status_code = 201
        return {"id": len(created), **request.json()}

    server.post("http://label-studio.test/api/projects", json=create_project)
    result = CliRunner().invoke(app, ["label", "init"])
    assert result.exit_code == 0, result.output
    assert [row["title"] for row in created] == [f"linear-ml · {p.title}" for p in PROJECTS]
    assert [row["label_config"] for row in created] == [p.label_config for p in PROJECTS]
    assert not (data_dir / "labeled").exists()
    assert all(
        request.headers["Authorization"] == "Token audit-label-token"
        for request in server.request_history
    )


def test_label_sync_exports_real_sdk_annotations(label_server):
    server, data_dir = label_server
    project = next(p for p in PROJECTS if p.task == "nlp.ticket_triage")
    exported = [{"id": 31, "data": {"text": "Cannot sign in"}, "annotations": [{"id": 9}]}]
    server.get(
        "http://label-studio.test/api/projects",
        json={
            "results": [{"id": 7, "title": f"linear-ml · {project.title}"}],
            "next": None,
        },
    )
    server.get(
        "http://label-studio.test/api/projects/7",
        json={
            "id": 7,
            "title": f"linear-ml · {project.title}",
            "label_config": project.label_config,
        },
    )
    server.get("http://label-studio.test/api/projects/7/export", json=exported)
    result = CliRunner().invoke(app, ["label", "sync"])
    assert result.exit_code == 0, result.output
    output = data_dir / "labeled" / project.task / "annotations.json"
    assert output.exists(), result.output
    assert json.loads(output.read_text()) == exported
    assert all(
        request.headers["Authorization"] == "Token audit-label-token"
        for request in server.request_history
    )

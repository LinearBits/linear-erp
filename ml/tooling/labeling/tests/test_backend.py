from base64 import b64encode
from importlib.metadata import version

import pytest
from label_studio_ml import api
from label_studio_ml.model import LabelStudioMLBase
from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.labeling import ml_backend, wsgi
from linearml_erp.labeling.projects import PROJECTS
from linearml_erp.tasks.nlp.sentiment import Sentiment
from linearml_erp.tasks.vision.image_tagging import ImageTagging

CONFIG = """<View><Text name="text" value="$text"/>
<Choices name="sentiment" toName="text" choice="single">
<Choice value="Negative"/><Choice value="Positive"/>
</Choices></View>"""


@pytest.fixture
def client(monkeypatch):
    calls = []
    monkeypatch.setattr(api, "BASIC_AUTH", None)
    monkeypatch.delenv("BASIC_AUTH_USER", raising=False)
    monkeypatch.delenv("BASIC_AUTH_PASS", raising=False)
    monkeypatch.delenv("LABEL_STUDIO_ML_ALLOWED_HOSTS", raising=False)

    class Predictor:
        def predict_records(self, task_name, records):
            calls.append((task_name, records))
            return [
                {"prediction": index % 2, "confidence": 0.9 - index * 0.1}
                for index, _ in enumerate(records)
            ]

    monkeypatch.setattr(ml_backend, "get_predictor", lambda: Predictor())
    monkeypatch.setattr(ml_backend, "get_task", lambda _: Sentiment())
    monkeypatch.setenv("LINEAR_ML_LS_TASK", "nlp.sentiment")
    app = wsgi.create_wsgi_app()
    app.config["TESTING"] = True
    return app.test_client(), calls


def test_imports_real_modern_upstream():
    assert ml_backend._HAS_LS_ML is True
    assert issubclass(ml_backend.LinearMLBackend, LabelStudioMLBase)
    assert wsgi.app is not None
    assert version("label-studio-ml") == "2.0.1.dev0"


def test_health_returns_actual_custom_backend(client):
    http, _ = client
    response = http.get("/health")
    assert response.status_code == 200
    assert response.json["status"] == "UP"
    assert response.json["model_class"] == "LinearMLBackend"


def test_setup_and_predict_preserve_choices_scores_and_records(client):
    http, calls = client
    setup = http.post("/setup", json={"project": "17.1000", "schema": CONFIG})
    assert setup.status_code == 200
    assert setup.json["model_version"] == "0.0.1"
    response = http.post(
        "/predict",
        json={
            "project": "17.1000",
            "label_config": CONFIG,
            "tasks": [{"data": {"text": "bad"}}, {"data": {"text": "good"}}],
            "params": {"context": {"result": []}},
        },
    )
    assert response.status_code == 200, response.json
    results = response.json["results"]
    assert [row["result"][0]["value"]["choices"] for row in results] == [["Negative"], ["Positive"]]
    assert [row["score"] for row in results] == [0.9, 0.8]
    assert all(row["model_version"] == "nlp.sentiment" for row in results)
    assert all(row["result"][0]["from_name"] == "sentiment" for row in results)
    assert all(row["result"][0]["to_name"] == "text" for row in results)
    assert calls == [
        (
            "nlp.sentiment",
            [
                {"text": "bad", "response_id": "label-studio-row-0"},
                {"text": "good", "response_id": "label-studio-row-1"},
            ],
        )
    ]


def test_setup_config_is_available_to_later_prediction(client):
    http, _ = client
    assert http.post("/setup", json={"project": "18.1000", "schema": CONFIG}).status_code == 200
    response = http.post(
        "/predict", json={"project": "18.1000", "tasks": [{"data": {"text": "bad"}}]}
    )
    assert response.status_code == 200, response.json
    assert response.json["results"][0]["result"][0]["value"]["choices"] == ["Negative"]


def test_different_project_label_configs_remain_independent(client):
    http, _ = client
    second_config = CONFIG.replace("Negative", "Reject").replace("Positive", "Approve")
    for project, config in [("19.1000", CONFIG), ("20.1000", second_config)]:
        assert http.post("/setup", json={"project": project, "schema": config}).status_code == 200
    for project, expected in [("19.1000", "Negative"), ("20.1000", "Reject")]:
        response = http.post(
            "/predict", json={"project": project, "tasks": [{"data": {"text": "example"}}]}
        )
        assert response.status_code == 200, response.json
        assert response.json["results"][0]["result"][0]["value"]["choices"] == [expected]


def test_empty_prediction_batch_keeps_contract(client):
    http, calls = client
    response = http.post(
        "/predict", json={"project": "21.1000", "label_config": CONFIG, "tasks": []}
    )
    assert response.status_code == 200, response.json
    assert response.json == {"results": []}
    assert calls == [("nlp.sentiment", [])]


def test_documented_factory_without_project_configuration(client):
    _, calls = client
    model = ml_backend.create_backend(task_name="nlp.ticket_triage")
    result = model.predict([{"data": {"text": "Cannot sign in"}}])
    assert result[0]["result"][0]["value"]["choices"] == ["0"]
    assert calls == [
        ("nlp.ticket_triage", [{"text": "Cannot sign in", "response_id": "label-studio-row-0"}])
    ]


def test_binary_scores_rate_the_predicted_label(monkeypatch):
    class Predictor:
        def predict_records(self, task_name, records):
            return [{"prediction": 0, "score": 0.02}, {"prediction": 1, "score": 0.97}]

    monkeypatch.setattr(ml_backend, "get_predictor", lambda: Predictor())
    monkeypatch.setattr(ml_backend, "get_task", lambda _: Sentiment())
    model = ml_backend.create_backend(task_name="nlp.sentiment")
    results = model.predict([{"data": {"text": "bad"}}, {"data": {"text": "good"}}])
    assert [round(row["score"], 6) for row in results] == [0.98, 0.97]


def test_a_prediction_without_a_score_reports_no_confidence(monkeypatch):
    class Predictor:
        def predict_records(self, task_name, records):
            return [{"prediction": 0}, {"prediction": 1, "score": float("nan")}]

    monkeypatch.setattr(ml_backend, "get_predictor", lambda: Predictor())
    monkeypatch.setattr(ml_backend, "get_task", lambda _: Sentiment())
    model = ml_backend.create_backend(task_name="nlp.sentiment")
    results = model.predict([{"data": {"text": "bad"}}, {"data": {"text": "good"}}])
    assert [row["score"] for row in results] == [0.0, 0.0]


@pytest.mark.parametrize(
    "path,payload",
    [
        ("/health", None),
        ("/setup", {"project": "22.1000", "schema": CONFIG}),
        ("/predict", {"project": "22.1000", "label_config": CONFIG, "tasks": []}),
    ],
)
def test_basic_auth_environment_protects_all_protocol_endpoints(client, monkeypatch, path, payload):
    http, _ = client
    monkeypatch.setenv("BASIC_AUTH_USER", "audit-user")
    monkeypatch.setenv("BASIC_AUTH_PASS", "audit-password")
    wsgi.create_wsgi_app()
    method = http.get if payload is None else http.post
    options = {} if payload is None else {"json": payload}
    assert method(path, **options).status_code == 401
    wrong = b64encode(b"audit-user:wrong").decode()
    assert method(path, headers={"Authorization": f"Basic {wrong}"}, **options).status_code == 401
    correct = b64encode(b"audit-user:audit-password").decode()
    assert method(path, headers={"Authorization": f"Basic {correct}"}, **options).status_code == 200


@pytest.mark.parametrize("host", ["localhost:9091", "127.0.0.1:9091", "label-studio-ml:9090"])
def test_local_and_container_hosts_remain_available(client, host):
    http, _ = client
    assert http.get("/health", headers={"Host": host}).status_code == 200


def test_hostile_host_cannot_read_or_change_schema(client):
    http, _ = client
    headers = {"Host": "evil.example:9091", "Origin": "http://evil.example:9091"}
    assert http.get("/health", headers=headers).status_code == 400
    response = http.post("/setup", headers=headers, json={"project": "hostile.1", "schema": CONFIG})
    assert response.status_code == 400


@pytest.mark.parametrize(
    "origin",
    ["http://evil.example", "null", "http://localhost.evil.example", "http://user@localhost"],
)
def test_foreign_or_invalid_browser_origins_are_rejected(client, origin):
    http, _ = client
    response = http.post(
        "/setup", headers={"Origin": origin}, json={"project": "foreign.1", "schema": CONFIG}
    )
    assert response.status_code == 403


@pytest.mark.parametrize("origin", ["http://localhost:8085", "http://127.0.0.1:8085"])
def test_local_browser_origins_remain_available(client, origin):
    http, _ = client
    assert http.get("/health", headers={"Origin": origin}).status_code == 200


def test_explicit_proxy_host_is_supported_without_trusting_other_origins(client, monkeypatch):
    http, _ = client
    monkeypatch.setenv("LABEL_STUDIO_ML_ALLOWED_HOSTS", "localhost,labeling.internal")
    wsgi.create_wsgi_app()
    headers = {"Host": "labeling.internal", "Origin": "https://labeling.internal"}
    assert http.get("/health", headers=headers).status_code == 200
    headers["Origin"] = "https://evil.example"
    assert http.get("/health", headers=headers).status_code == 403


def test_existing_domain_identity_and_fields_are_preserved(client):
    _, calls = client
    data = {"text": "helpful", "response_id": "survey-42", "company_id": "company-a"}
    model = ml_backend.create_backend()
    model.predict([{"id": 100, "data": data}])
    assert calls == [("nlp.sentiment", [data])]
    assert data == {"text": "helpful", "response_id": "survey-42", "company_id": "company-a"}


def test_single_text_identity_uses_label_studio_task_id_including_zero(client):
    _, calls = client
    ml_backend.create_backend().predict([{"id": 0, "data": {"text": "helpful"}}])
    assert calls == [("nlp.sentiment", [{"text": "helpful", "response_id": 0}])]


def test_missing_label_studio_task_ids_are_deterministic_per_request(client):
    _, calls = client
    tasks = [{"data": {"text": "good"}}, {"data": {"text": "bad"}}]
    model = ml_backend.create_backend()
    model.predict(tasks)
    model.predict(tasks)
    assert calls[0] == calls[1]
    assert [row["response_id"] for row in calls[0][1]] == [
        "label-studio-row-0",
        "label-studio-row-1",
    ]


def test_composite_identity_is_preserved_and_missing_parts_are_not_invented(client, monkeypatch):
    _, calls = client
    task = Sentiment()
    task.spec = FeatureSpec(id_cols=["response_id", "company_id"], text=["text"])
    monkeypatch.setattr(ml_backend, "get_task", lambda _: task)
    model = ml_backend.create_backend()
    data = {"text": "good", "response_id": "survey-42", "company_id": "company-a"}
    model.predict([{"id": 100, "data": data}])
    assert calls == [("nlp.sentiment", [data])]
    with pytest.raises(ValueError, match="Missing task data identity 'company_id'"):
        model.predict([{"id": 100, "data": {"text": "good", "response_id": "survey-42"}}])
    assert len(calls) == 1


def test_null_identity_is_rejected_without_overwriting_the_domain_value(client):
    _, calls = client
    with pytest.raises(ValueError, match="identity 'response_id' must not be null"):
        ml_backend.create_backend().predict(
            [{"id": 100, "data": {"text": "good", "response_id": None}}]
        )
    assert calls == []


def test_identity_used_as_a_model_feature_requires_explicit_data(client, monkeypatch):
    _, calls = client
    task = Sentiment()
    task.spec = FeatureSpec(id_cols=["customer_id"], text=["text"], categorical=["customer_id"])
    monkeypatch.setattr(ml_backend, "get_task", lambda _: task)
    with pytest.raises(ValueError, match="Missing task data identity 'customer_id'"):
        ml_backend.create_backend().predict([{"id": 100, "data": {"text": "good"}}])
    assert calls == []


def test_vision_task_data_and_domain_ids_are_preserved_without_a_text_spec(client, monkeypatch):
    _, calls = client
    monkeypatch.setattr(ml_backend, "get_task", lambda _: ImageTagging())
    data = {
        "image": "https://example.test/asset.png",
        "image_path": "/images/asset.png",
        "image_id": "asset-42",
    }
    ml_backend.create_backend(task_name="vision.image_tagging").predict([{"id": 100, "data": data}])
    assert calls == [("vision.image_tagging", [{**data, "text": data["image"]}])]


@pytest.mark.parametrize(
    "choices,expected",
    [
        (("positive", "negative"), ("negative", "positive")),
        (("negative", "positive"), ("negative", "positive")),
        (("PoSiTiVe", "NeGaTiVe"), ("NeGaTiVe", "PoSiTiVe")),
        (("Reject", "Approve"), ("Reject", "Approve")),
    ],
)
def test_sentiment_semantics_preserve_existing_order_case_and_custom_labels(
    client, choices, expected
):
    http, _ = client
    config = CONFIG.replace('value="Negative"', f'value="{choices[0]}"').replace(
        'value="Positive"', f'value="{choices[1]}"'
    )
    response = http.post(
        "/predict",
        json={
            "project": "semantic.1000",
            "label_config": config,
            "tasks": [{"data": {"text": "bad"}}, {"data": {"text": "good"}}],
        },
    )
    assert response.status_code == 200, response.json
    assert [row["result"][0]["value"]["choices"][0] for row in response.json["results"]] == list(
        expected
    )


def test_canonical_sentiment_project_follows_the_model_class_order():
    project = next(project for project in PROJECTS if project.task == "nlp.sentiment")
    assert project.label_config.index('value="negative"') < project.label_config.index(
        'value="positive"'
    )
    assert Sentiment.class_labels == ("negative", "positive")


def test_partially_renamed_semantic_labels_require_an_explicit_consistent_mapping(client):
    _, _ = client
    config = CONFIG.replace('value="Negative"', 'value="Other"')
    model = ml_backend.LinearMLBackend(project_id="partial-semantic", label_config=config)
    with pytest.raises(ValueError, match="each model class exactly once"):
        model.predict([{"data": {"text": "good"}}])

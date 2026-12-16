import pytest
from pydantic import ValidationError

from demo_backend.config import Settings


def test_defaults_are_valid_and_production_by_default():
    s = Settings.from_env({})
    assert s.env == "production"
    assert s.admin_enabled is False
    assert s.workers == 16


def test_env_parsing_and_admin_enabled_in_development():
    s = Settings.from_env({"DEMO_ENV": "development", "DEMO_WORKERS": "4", "DEMO_SLOW_MS": "12.5"})
    assert (s.workers, s.slow_ms, s.admin_enabled) == (4, 12.5, True)


def test_unknown_variable_is_rejected():
    with pytest.raises(ValueError, match="DEMO_WORKERZ"):
        Settings.from_env({"DEMO_WORKERZ": "4"})


@pytest.mark.parametrize("env", [
    {"DEMO_WORKERS": "0"},
    {"DEMO_MAX_QUEUE": "-1"},
    {"DEMO_ENV": "staging"},
    {"DEMO_DB_MODE": "postgres"},  # missing DATABASE_URL
    {"DEMO_CPU_ITERATIONS": "10", "DEMO_MAX_CPU_ITERATIONS": "5"},
])
def test_invalid_configuration_is_rejected(env):
    with pytest.raises((ValidationError, ValueError)):
        Settings.from_env(env)


def test_secrets_not_in_repr():
    s = Settings(admin_token="s3cret", db_mode="postgres", database_url="postgresql://u:pw@h/db")
    assert "s3cret" not in repr(s)
    assert "pw@h" not in repr(s)

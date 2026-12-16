"""ASGI entry point: ``uvicorn demo_backend.main:app``."""

from .app import create_app
from .config import load_settings
from .logging_setup import configure_logging

configure_logging()
app = create_app(load_settings())

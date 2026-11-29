import os

from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    model_config = SettingsConfigDict(env_prefix="ORDERS_")

    database_url: str
    redis_host: str = "localhost"
    kafka_brokers: str = "localhost:9092"
    payments_url: str = "http://payments:8080"
    cache_ttl_seconds: int = 300


settings = Settings()

SENTRY_DSN = os.getenv("SENTRY_DSN")
LOG_LEVEL = os.environ.get("LOG_LEVEL", "info")

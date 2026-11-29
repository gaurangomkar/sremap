from pydantic_settings import BaseSettings, SettingsConfigDict

DEBUG = True


class Settings(BaseSettings):
    model_config = SettingsConfigDict(env_prefix="SHOP_")
    database_url: str
    cache_ttl: int = 30

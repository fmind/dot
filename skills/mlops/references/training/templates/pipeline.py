"""Leakage-free Polars preprocessing, Pandera row validation, and scikit-learn holdout evaluation."""

import pandera.polars as pa
import polars as pl
from pandera.typing.polars import Series  # ty: ignore[possibly-missing-import] - optional polars extra guard
from sklearn.dummy import DummyRegressor
from sklearn.linear_model import Ridge
from sklearn.metrics import r2_score, root_mean_squared_error
from sklearn.model_selection import train_test_split
from sklearn.pipeline import Pipeline
from sklearn.preprocessing import StandardScaler

from .settings import JobConfig

__all__ = [
    "FeatureSchema",
    "TargetSchema",
    "build_pipeline",
    "predict",
    "prepare_features",
    "train_and_evaluate",
    "validate_target",
]


class FeatureSchema(pa.DataFrameModel):
    """Row-wise feature schema enforced identically at training and serving boundaries."""

    x1: Series[float] = pa.Field(ge=0.0)  # ty: ignore[unsound-assignment] - Pandera Field() descriptor returns Any
    x2: Series[float]

    @pa.check("x1", "x2")
    @classmethod
    def _features_are_finite(cls, data: pa.PolarsData) -> pl.LazyFrame:
        return data.lazyframe.select(pl.col(data.key).is_finite())


class TargetSchema(pa.DataFrameModel):
    """Target contract enforced at the training boundary (non-null and finite)."""

    target: Series[float] = pa.Field(nullable=False)  # ty: ignore[unsound-assignment] - Pandera Field() descriptor returns Any

    @pa.check("target")
    @classmethod
    def _target_is_finite(cls, data: pa.PolarsData) -> pl.LazyFrame:
        return data.lazyframe.select(pl.col(data.key).is_finite())


def prepare_features(frame: pl.LazyFrame) -> pl.DataFrame:
    """Validate raw Pandera constraints before applying stateless row transforms."""
    validated = FeatureSchema.validate(frame.select("x1", "x2").collect())
    return validated.with_columns((pl.col("x1") * 2.0).alias("x1"))


def validate_target(frame: pl.DataFrame, target_column: str) -> pl.Series:
    """Validate the configured target column as non-null and finite at the Pandera boundary."""
    validated = TargetSchema.validate(frame.select(pl.col(target_column).alias("target")))
    return validated.get_column("target").alias(target_column)


def build_pipeline(*, alpha: float = 1.0) -> Pipeline:
    """Construct a scikit-learn pipeline keeping fitted transforms out of global preprocessing."""
    pipeline = Pipeline([("scaler", StandardScaler()), ("model", Ridge(alpha=alpha))])
    pipeline.set_output(transform="polars")
    return pipeline


def train_and_evaluate(frame: pl.LazyFrame, config: JobConfig) -> tuple[Pipeline, dict[str, float]]:
    """Split train/holdout reproducibly, fit the pipeline on train only, and score the holdout split."""
    if config.target_column in {"x1", "x2"}:
        raise ValueError(f"target_column must not collide with feature columns: {config.target_column!r}")
    collected = frame.select("x1", "x2", config.target_column).collect()
    # Random split fits i.i.d. rows only. Use timestamp-cutoff splits with a time-duration embargo
    # on panel time series (TimeSeriesSplit(gap=...) counts rows, not time) and group-disjoint
    # splitters (GroupShuffleSplit/GroupKFold) on entity data.
    raw_train, raw_test = train_test_split(
        collected,
        test_size=config.test_fraction,
        random_state=config.seed,
    )
    x_train = prepare_features(raw_train.lazy())
    y_train = validate_target(raw_train, config.target_column)
    x_test = prepare_features(raw_test.lazy())
    y_test = validate_target(raw_test, config.target_column)
    if len(y_train) < 1:
        raise ValueError("training split requires at least one row")
    if len(y_test) < 2:
        raise ValueError("holdout split requires at least two rows to compute R2")
    baseline = DummyRegressor(strategy="mean").fit(x_train, y_train)
    pipeline = build_pipeline(alpha=config.alpha)
    pipeline.fit(x_train, y_train)
    predictions = pipeline.predict(x_test)
    metrics = {
        "baseline_rmse": float(root_mean_squared_error(y_test, baseline.predict(x_test))),
        "rmse": float(root_mean_squared_error(y_test, predictions)),
        "r2": float(r2_score(y_test, predictions)),
    }
    return pipeline, metrics


def predict(pipeline: Pipeline, frame: pl.LazyFrame) -> list[float]:
    """Run serving-safe inference using the exact same feature contract as training."""
    features = prepare_features(frame)
    if features.is_empty():
        return []
    return [float(value) for value in pipeline.predict(features).tolist()]

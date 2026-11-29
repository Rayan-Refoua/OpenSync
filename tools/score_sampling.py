"""Score both completed sampling runs against the original synthetic timing labels."""
import argparse
import json
from pathlib import Path

import numpy as np


def read(path):
    return json.loads(path.read_text(encoding="utf-8"))


def score(truth, payload):
    models = {payload["recordings"][m["recording"]]["name"]: m for m in payload["timing_models"]}
    anchor = models["main_reference.wav"]
    gold_reference = next(r for r in truth["recordings"] if r["name"] == "main_reference.wav")

    def knots(model, duration):
        start = model["component_offset_seconds"]
        return np.array(model.get("timing_knots") or [[0, start], [duration, start+model["rate"]*duration]])

    reference = knots(anchor, gold_reference["seconds"])
    errors, false_accepts, missed = {}, [], []
    for r in truth["recordings"]:
        if r["tier"] == "reference":
            continue
        model = models[r["name"]]
        accepted = (model["globally_resolved"] and model["component"] == anchor["component"] and
                    model["component_size"] > 1 and not model["status"].startswith("provisional"))
        if r["expected"] != "matched":
            if accepted or model["status"] == "unresolved_disconnected_group" and model["component_size"] > 1:
                false_accepts.append(r["name"])
            continue
        if not accepted:
            missed.append(r["name"])
            continue
        gold = np.array(r["truth_knots"])
        x = np.linspace(0, min(r["seconds"], gold_reference["seconds"]-gold[0, 1]-1), 9)
        projection = np.interp(x, *knots(model, r["seconds"]).T)
        actual = np.interp(projection, reference[:, 1], reference[:, 0])
        errors[r["name"]] = float(np.max(abs(actual-np.interp(x, *gold.T)))*1000)
    thresholds = truth["gate"]
    failures = [r["name"] for r in truth["recordings"] if r["name"] in errors and
                errors[r["name"]] > thresholds["hard_offset_limit_ms" if r["tier"] == "hard" else "offset_limit_ms"]]
    return {"correct": len(errors)-len(failures), "false_accepts": false_accepts, "unresolved": missed,
            "over_error_budget": failures, "worst_error_ms_by_clip": errors,
            "provisional_placements": len(payload["graph"]["provisional_placements"] or [])}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("truth", type=Path)
    p.add_argument("results", type=Path)
    a = p.parse_args()
    truth = read(a.truth)
    stats = read(a.results/"comparison.json")
    outcomes = {}
    for arm in ("synthetic-16k", "synthetic-8k"):
        folder = stats[arm].get("artifact_folder", arm)
        outcomes[arm] = score(truth, read(a.results/folder/"project/OpenSync.opensync")["payload"])
    (a.results/"accuracy.json").write_text(json.dumps(outcomes, indent=2), encoding="utf-8")


if __name__ == "__main__":
    main()

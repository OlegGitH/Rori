#!/usr/bin/env python3
"""Check that a run's jobs, read from stdin as JSON, include completed and reviewed work."""
import json
import sys


def problem(jobs):
    work = [job for job in jobs if not job.get("parent_job_id") and job.get("assigned_role") != "critic"]
    if not work:
        return "no specialist job exists"
    for job in work:
        if job.get("status") != "completed" or not job.get("result_id"):
            return "specialist job {} is {}: {}".format(job.get("ref"), job.get("status"), job.get("error"))
        reviews = [item for item in jobs if item.get("parent_job_id") == job["id"] and item.get("assigned_role") == "critic"]
        if not any(item.get("status") == "completed" and item.get("result_id") for item in reviews):
            return "specialist job {} has no completed critic review".format(job.get("ref"))
    return None


if __name__ == "__main__":
    message = problem(json.load(sys.stdin))
    if message:
        raise SystemExit("Run {}: {}".format(sys.argv[1] if len(sys.argv) > 1 else "", message))

"""Validate the protected release boundary before publishing any candidate."""


def validate(environment, ref, protected):
    if ref != "refs/heads/main" or protected != "true":
        raise ValueError("Release requires protected main; arbitrary dispatch refs cannot sign images")
    if not any(rule.get("type") == "required_reviewers" and rule.get("reviewers")
               for rule in environment.get("protection_rules", [])):
        raise ValueError("Configure required release reviewers before publishing")
    policy = environment.get("deployment_branch_policy") or {}
    if policy.get("protected_branches") is not True or policy.get("custom_branch_policies") is True:
        raise ValueError("Release environment must require protected deployment branches")


def validate_image_repository(requested, approved):
    """Bind publication to the protected release environment's GAR repository.

    Dispatch input is a confirmation, never an authority to choose a different
    project, repository, host or nested namespace. Missing approval fails closed.
    Keep the host aligned with the workflow's explicitly configured GAR login.
    """
    import re
    pattern = r"europe-west1-docker\.pkg\.dev/[a-z][a-z0-9-]{4,28}[a-z0-9]/[a-z][a-z0-9_-]{0,62}"
    if not isinstance(approved, str) or re.fullmatch(pattern, approved) is None:
        raise ValueError("Configure a valid RELEASE_IMAGE_REPOSITORY in the protected release environment")
    if requested != approved:
        raise ValueError("Requested image repository differs from the approved release destination")
    return approved

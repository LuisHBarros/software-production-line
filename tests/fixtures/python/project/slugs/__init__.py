"""Turns titles into the last part of a URL."""

import re


def slugify(title):
    """Lower case letters and digits, with single dashes between the words."""
    return re.sub(r"[^a-z0-9]+", "-", title.lower())

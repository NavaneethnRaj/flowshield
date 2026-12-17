"""Passwords (Argon2id), opaque bearer tokens (stored as SHA-256), constant-time checks."""

import hashlib
import hmac
import secrets

from argon2 import PasswordHasher
from argon2.exceptions import InvalidHashError, VerificationError, VerifyMismatchError

# argon2-cffi defaults follow RFC 9106's second recommended profile
# (Argon2id, t=3, m=64 MiB, p=4).
_hasher = PasswordHasher()
# Verifying against a dummy hash for unknown users keeps the timing of a
# failed login independent of whether the username exists.
_DUMMY_HASH = _hasher.hash(secrets.token_urlsafe(16))

SESSION_PREFIX = "fss_"
GATEWAY_PREFIX = "fsg_"


def hash_password(password: str) -> str:
    return _hasher.hash(password)


def verify_password(stored_hash: str | None, password: str) -> bool:
    try:
        return _hasher.verify(stored_hash or _DUMMY_HASH, password) and stored_hash is not None
    except (VerifyMismatchError, VerificationError, InvalidHashError):
        return False


def needs_rehash(stored_hash: str) -> bool:
    return _hasher.check_needs_rehash(stored_hash)


def new_token(prefix: str) -> str:
    """256 bits of randomness. Only its SHA-256 is stored."""
    return prefix + secrets.token_urlsafe(32)


def token_hash(token: str) -> str:
    return hashlib.sha256(token.encode()).hexdigest()


def same(a: str, b: str) -> bool:
    return hmac.compare_digest(a.encode(), b.encode())


def password_problems(password: str, username: str, min_length: int) -> list[str]:
    problems = []
    if len(password) < min_length:
        problems.append(f"password must be at least {min_length} characters")
    if len(password) > 256:
        problems.append("password must be at most 256 characters")
    if username and username.lower() in password.lower():
        problems.append("password must not contain the username")
    if len(set(password)) < 5:
        problems.append("password is too repetitive")
    return problems

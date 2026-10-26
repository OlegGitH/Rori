#!/usr/bin/env python3
"""Create local credentials once; never overwrite existing configuration."""
import os
import secrets
import base64

try:
    fd = os.open('.env', os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600)
except FileExistsError:
    print('.env already exists; left unchanged.')
else:
    with os.fdopen(fd, 'w') as config:
        for name in ('POSTGRES_PASSWORD', 'JARVIS_DB_PASSWORD', 'JARVIS_API_TOKEN'):
            config.write(f'{name}={secrets.token_hex(32)}\n')
        config.write('OPENAI_MODEL=gpt-4.1\nOPENAI_API_KEY=\n')
    print('Created .env with local credentials.')

os.makedirs('.paro', mode=0o700, exist_ok=True)
os.chmod('.paro', 0o700)
try:
    key_fd = os.open('.paro/vault.key', os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600)
except FileExistsError:
    print('.paro/vault.key already exists; left unchanged.')
else:
    with os.fdopen(key_fd, 'w') as key_file:
        key_file.write(base64.b64encode(secrets.token_bytes(32)).decode('ascii') + '\n')
    print('Created .paro/vault.key for encrypted provider credentials.')

INSERT INTO users (
    username,
    password_hash,
    role
)
VALUES (
    'admin',
    '$2a$10$/4CHfdiYCHGYiZbRYAih0.cMFYso/NaRLozi4l1txDDI1o1fXx7c6',
    'admin'
)
ON CONFLICT (username) DO UPDATE
SET
    password_hash = EXCLUDED.password_hash,
    role = EXCLUDED.role;
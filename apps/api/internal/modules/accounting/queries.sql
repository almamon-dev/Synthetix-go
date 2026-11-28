-- name: ListAccounts :many
SELECT
    a.id,
    a.code,
    a.name,
    a.type,
    a.is_active,
    COALESCE(SUM(jl.debit_cents), 0)::bigint AS total_debit_cents,
    COALESCE(SUM(jl.credit_cents), 0)::bigint AS total_credit_cents
FROM accounts a
LEFT JOIN journal_lines jl ON jl.account_id = a.id AND jl.tenant_id = a.tenant_id
WHERE a.tenant_id = $1
GROUP BY a.id
ORDER BY a.code ASC;

-- name: CreateAccount :one
INSERT INTO accounts (tenant_id, code, name, type)
VALUES ($1, $2, $3, $4)
RETURNING id, code, name, type, is_active, created_at;

-- name: ListJournalEntries :many
SELECT id, voucher_no, entry_date, description, status, created_at
FROM journal_entries
WHERE tenant_id = $1
ORDER BY entry_date DESC, created_at DESC
LIMIT $2 OFFSET $3;


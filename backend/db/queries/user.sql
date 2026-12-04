-- name: CreateUser :one
insert into users (email, password_hash)
  values ($1, $2)
  returning id;

-- name: GetUserByEmail :one
select * from users where email = $1;

-- name: GetUserEmailById :one
select email from users where id = $1;

-- name: GetUserById :one 
select * from users where id = $1;

-- name: ChangeUserEmail :exec
update users set email = $1 where id = $2;

-- name: ChangeUserPassword :exec
update users set password_hash = $1 where id = $2;



-- name: GetUserPasswordHash :one
select password_hash from users where id = $1;


-- name: DeactivateUser :exec
update users set active = false where id = $1;

-- name: ActivateUser :exec
update users set active = true where id = $1;

-- name: DeleteUser :execrows
-- cascades to remotes, remote_secrets (stored private keys), files and password_resets
delete from users where id = $1;

-- name: CountUserFiles :one
select count(*) from files where user_id = $1;


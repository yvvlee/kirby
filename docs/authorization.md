# Authorization

Authentication identifies the user via an access JWT (`user_id` and `session_id` only). Every management request authorizes against the database using project membership and environment permissions.

## System vs. Project Scope

- **System administrators** manage users and global system settings (such as enabling/disabling self-registration). They have no implicit access to projects.
- **Signed-in users** can create projects and automatically become `Owner` of projects they create.

## Project Roles

Roles are fixed in descending order: `Owner` > `Maintainer` > `Member` > `Guest`.

- A project can have multiple `Owner`s; the last `Owner` cannot be removed or demoted.
- Only `Owner`s can edit or delete a project and create, edit, or delete its environments.
- `Owner`s and `Maintainer`s can add, update, or remove members whose role is no higher than their own, and cannot assign a role higher than their own.

## Environment Permission Matrix

Each environment has four permission points initialized with the following defaults:

| Permission | Owner | Maintainer | Member | Guest |
|---|:---:|:---:|:---:|:---:|
| Read (configs, metadata, snapshots, exports) | Yes | Yes | Yes | Yes |
| Write (configs, structures, enums, snapshots, imports, uploads) | Yes | Yes | Yes | No |
| Publish / Unpublish | Yes | Yes | No | No |
| Manage API Keys | Yes | Yes | No | No |

- `Owner` permissions are unconditional and cannot be revoked.
- `Owner`s and `Maintainer`s can customize `Maintainer`, `Member`, and `Guest` grants per environment.
- Snapshot export requires `Read` on the source environment; snapshot import requires `Read` on the source and `Write` on the target (imports create drafts and never auto-publish).

## Members & Invitations

- `Owner`s and `Maintainer`s can add existing users directly by search, or generate single-use invitation links (24-hour TTL, stored as a hash) when self-registration is enabled.
- Invitation links enforce the same role hierarchy ceiling and require explicit confirmation from the recipient.

## Project Deletion

Only a project `Owner` can delete a project. Deletion removes all project-owned database records (environments, configs, structures, enums, snapshots, API keys, invitations, members, grants, and import records) in one transaction while preserving audit logs. Published objects in S3 are retained to avoid breaking external references.

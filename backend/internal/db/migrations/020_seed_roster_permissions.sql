-- S5 upgrade for installations that have already seeded their role templates.
-- Keep these grants aligned with DefaultRoleTemplates.
INSERT INTO role_permissions (role, permission_key, created_at)
SELECT roles.role, perms.permission_key, datetime('now')
  FROM (SELECT 'super_admin' AS role UNION ALL SELECT 'hr') AS roles
 CROSS JOIN (SELECT 'menu.roster.view' AS permission_key
             UNION ALL SELECT 'menu.roster.create'
             UNION ALL SELECT 'menu.roster.delete') AS perms
 WHERE NOT EXISTS (
   SELECT 1 FROM role_permissions rp
    WHERE rp.role = roles.role AND rp.permission_key = perms.permission_key
 );

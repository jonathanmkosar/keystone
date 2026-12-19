-- Keystone has no browser of its own (decision 1049): a browser for the
-- agent comes from a connector. The migrations that made its tables and
-- its column (20261127T090000, 20261128T204500, 20261128T230000 and
-- 20261219T130000) ran on installs already, so they stay, and this one
-- takes back what they added.
DROP TABLE IF EXISTS browser_site_holds;
DROP TABLE IF EXISTS browser_shots;
DROP TABLE IF EXISTS browser_sites;
ALTER TABLE tool_approvals DROP COLUMN leave_site;

-- What a person had set for it: its settings, and the policies of its
-- tools. Nothing reads either now.
DELETE FROM tenant_settings WHERE key GLOB 'agents.browser_*';
DELETE FROM tool_policies WHERE tool GLOB 'browser_*';

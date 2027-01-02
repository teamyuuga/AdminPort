-- Run in the dedicated AdminPort database as its owner after migrations.
REVOKE ALL ON DATABASE adminport FROM PUBLIC;
GRANT CONNECT ON DATABASE adminport TO adminport;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO adminport;
GRANT SELECT, UPDATE(totp_ciphertext,totp_last_step) ON administrators TO adminport;
GRANT SELECT, INSERT, UPDATE ON admin_sessions TO adminport;
GRANT SELECT, INSERT, UPDATE, DELETE ON recovery_codes, sites, site_origins TO adminport;
GRANT INSERT ON audit_logs TO adminport;
GRANT SELECT, INSERT, UPDATE, DELETE ON visitors, analytics_sessions, events, withdrawn_visitors TO adminport;
GRANT SELECT, INSERT, UPDATE, DELETE ON traffic_registrations TO adminport;
GRANT SELECT, INSERT, UPDATE, DELETE ON observation_receipts, heatmap_daily, diagnostics_daily TO adminport;
GRANT SELECT, INSERT, UPDATE, DELETE ON archived_daily_counts TO adminport;
GRANT SELECT, INSERT ON aggregate_campaigns TO adminport;
GRANT SELECT, INSERT, UPDATE, DELETE ON aggregate_analytics TO adminport;

CREATE DATABASE gopherledgerdb;

CREATE ROLE gopherledger_app WITH LOGIN PASSWORD 'Zezezknight2007!';

\c gopherledgerdb

GRANT CONNECT ON DATABASE gopherledgerdb TO gopherledger_app;
GRANT CREATE, USAGE ON SCHEMA public TO gopherledger_app;

ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO gopherledger_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT, UPDATE ON SEQUENCES TO gopherledger_app;
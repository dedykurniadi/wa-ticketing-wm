-- +goose Up
CREATE TABLE multiping_devices (
    host       TEXT        PRIMARY KEY,
    device     TEXT        NOT NULL DEFAULT '',
    status     TEXT        NOT NULL DEFAULT 'up',
    down_since TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE service_devices (
    service_id BIGINT NOT NULL REFERENCES services (id) ON DELETE CASCADE,
    host       TEXT   NOT NULL REFERENCES multiping_devices (host) ON DELETE CASCADE,
    PRIMARY KEY (service_id, host)
);
CREATE INDEX service_devices_host_idx ON service_devices (host);

-- +goose Down
DROP TABLE service_devices;
DROP TABLE multiping_devices;

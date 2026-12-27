-- Skema. Dimuat ke database kosong yang sudah dipilih:
--   mariadb cctv_platform < database/schema.sql
-- Semua waktu disimpan dalam UTC.

CREATE TABLE users (
    id             BIGINT AUTO_INCREMENT PRIMARY KEY,
    name           VARCHAR(120) NOT NULL,
    email          VARCHAR(191) NOT NULL UNIQUE,
    password_hash  VARCHAR(255) NOT NULL,
    is_super_admin TINYINT(1)   NOT NULL DEFAULT 0,
    disabled_at    DATETIME(3)  NULL,
    created_at     DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE sessions (
    id           BIGINT AUTO_INCREMENT PRIMARY KEY,
    user_id      BIGINT       NOT NULL,
    token_hash   BINARY(32)   NOT NULL UNIQUE,
    kind         ENUM('web','mobile','tv') NOT NULL,
    device_name  VARCHAR(120) NOT NULL DEFAULT '',
    last_used_at DATETIME(3)  NOT NULL,
    expires_at   DATETIME(3)  NOT NULL,
    CONSTRAINT fk_sessions_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Link sekali pakai untuk membuat kata sandi; satu yang berlaku per user.
CREATE TABLE password_links (
    user_id    BIGINT      NOT NULL PRIMARY KEY,
    token_hash BINARY(32)  NOT NULL UNIQUE,
    expires_at DATETIME(3) NOT NULL,
    CONSTRAINT fk_password_links_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE workspaces (
    id            BIGINT AUTO_INCREMENT PRIMARY KEY,
    slug          VARCHAR(100) NOT NULL UNIQUE,
    name          VARCHAR(150) NOT NULL,
    timezone      VARCHAR(64)  NOT NULL DEFAULT 'Asia/Jakarta',
    edge_key_hash BINARY(32)   NOT NULL UNIQUE,
    wireguard_ip  VARCHAR(45)  NULL, -- satu-satunya alamat yang boleh menyiarkan untuk gedung ini
    created_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    UNIQUE KEY uk_wireguard_ip (wireguard_ip)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE cameras (
    id           BIGINT AUTO_INCREMENT PRIMARY KEY,
    workspace_id BIGINT       NOT NULL,
    camera_code  VARCHAR(100) NOT NULL,
    name         VARCHAR(150) NOT NULL,
    rtsp_url     VARCHAR(512) NOT NULL,
    rtsp_sub_url VARCHAR(512) NULL,
    is_active    TINYINT(1)   NOT NULL DEFAULT 1,
    main_codec        VARCHAR(16)  NULL, -- diisi heartbeat
    sub_codec         VARCHAR(16)  NULL,
    last_recording_at DATETIME(3)  NULL,
    last_error        VARCHAR(500) NULL,
    UNIQUE KEY uk_camera_code (workspace_id, camera_code),
    CONSTRAINT fk_cameras_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE node_status (
    workspace_id BIGINT      NOT NULL PRIMARY KEY,
    last_seen_at DATETIME(3) NOT NULL,
    data         JSON        NOT NULL,
    CONSTRAINT fk_node_status_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE recordings (
    id             BIGINT AUTO_INCREMENT PRIMARY KEY,
    segment_uid    CHAR(32)     NOT NULL UNIQUE,
    camera_id      BIGINT       NOT NULL,
    started_at     DATETIME(3)  NOT NULL,
    duration_ms    BIGINT       NOT NULL,
    file_size      BIGINT       NOT NULL,
    md5            CHAR(32)     NOT NULL,
    time_uncertain TINYINT(1)   NOT NULL DEFAULT 0, -- jam STB belum tersinkron saat merekam
    gdrive_file_id VARCHAR(191) NULL UNIQUE,
    status         ENUM('uploading','ready') NOT NULL DEFAULT 'uploading',
    uploaded_at    DATETIME(3)  NULL,
    created_at     DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    INDEX idx_recordings_time (camera_id, started_at),
    CONSTRAINT fk_recordings_camera FOREIGN KEY (camera_id) REFERENCES cameras(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE workspace_permissions (
    user_id      BIGINT NOT NULL,
    workspace_id BIGINT NOT NULL,
    role         ENUM('admin','viewer') NOT NULL,
    can_download TINYINT(1) NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, workspace_id),
    CONSTRAINT fk_wp_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT fk_wp_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE camera_permissions (
    user_id      BIGINT NOT NULL,
    camera_id    BIGINT NOT NULL,
    can_download TINYINT(1) NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, camera_id),
    CONSTRAINT fk_cp_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT fk_cp_camera FOREIGN KEY (camera_id) REFERENCES cameras(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Peringatan Telegram yang sedang berlaku, supaya satu kejadian hanya dikirim sekali.
CREATE TABLE alerts (
    kind    VARCHAR(16) NOT NULL,
    subject BIGINT      NOT NULL, -- id gedung atau kamera; 0 untuk Drive
    value   BIGINT      NOT NULL,
    at      DATETIME(3) NOT NULL,
    PRIMARY KEY (kind, subject)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

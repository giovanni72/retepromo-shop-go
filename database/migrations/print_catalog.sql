CREATE TABLE print_types (
    id bigserial PRIMARY KEY, name varchar(120) NOT NULL, supports_format boolean NOT NULL DEFAULT false,
    sort_order integer NOT NULL DEFAULT 0, active boolean NOT NULL DEFAULT true, revision bigint NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX print_types_name ON print_types (lower(name));
CREATE TABLE print_positions (
    id bigserial PRIMARY KEY, name varchar(120) NOT NULL, code varchar(64) NOT NULL UNIQUE,
    a3_percent_bp integer CHECK (a3_percent_bp BETWEEN 0 AND 10000), allows_upload boolean NOT NULL DEFAULT true,
    sort_order integer NOT NULL DEFAULT 0, active boolean NOT NULL DEFAULT true, revision bigint NOT NULL DEFAULT 0
);
CREATE TABLE print_codes (
    id bigserial PRIMARY KEY, code varchar(64) NOT NULL UNIQUE, name varchar(120) NOT NULL,
    active boolean NOT NULL DEFAULT true, revision bigint NOT NULL DEFAULT 0
);
CREATE TABLE print_tiers (
    id bigserial PRIMARY KEY, minimum integer NOT NULL UNIQUE CHECK (minimum BETWEEN 1 AND 999999),
    active boolean NOT NULL DEFAULT true, revision bigint NOT NULL DEFAULT 0
);
CREATE TABLE print_combinations (
    id bigserial PRIMARY KEY, code_id bigint NOT NULL REFERENCES print_codes,
    type_id bigint NOT NULL REFERENCES print_types, position_id bigint NOT NULL REFERENCES print_positions,
    guaranteed_quantity integer NOT NULL DEFAULT 0 CHECK (guaranteed_quantity BETWEEN 0 AND 999999),
    guaranteed_cents bigint NOT NULL DEFAULT 0 CHECK (guaranteed_cents BETWEEN 0 AND 99999999),
    active boolean NOT NULL DEFAULT true, revision bigint NOT NULL DEFAULT 0,
    UNIQUE (code_id, type_id, position_id), UNIQUE (code_id, id),
    CHECK ((guaranteed_quantity = 0) = (guaranteed_cents = 0))
);
CREATE TABLE print_prices (
    combination_id bigint NOT NULL REFERENCES print_combinations ON DELETE CASCADE,
    tier_id bigint NOT NULL REFERENCES print_tiers, unit_cents bigint NOT NULL CHECK (unit_cents BETWEEN 1 AND 99999999),
    setup_cents bigint NOT NULL DEFAULT 0 CHECK (setup_cents BETWEEN 0 AND 99999999),
    PRIMARY KEY (combination_id, tier_id)
);
CREATE TABLE product_print_codes (
    product_id bigint PRIMARY KEY REFERENCES catalog_products ON DELETE CASCADE,
    code_id bigint NOT NULL REFERENCES print_codes, minimum integer NOT NULL DEFAULT 1 CHECK (minimum BETWEEN 1 AND 999999),
    UNIQUE (product_id, code_id)
);
CREATE TABLE product_print_exclusions (
    product_id bigint NOT NULL, code_id bigint NOT NULL, combination_id bigint NOT NULL,
    PRIMARY KEY (product_id, combination_id),
    FOREIGN KEY (product_id, code_id) REFERENCES product_print_codes (product_id, code_id) ON DELETE CASCADE,
    FOREIGN KEY (code_id, combination_id) REFERENCES print_combinations (code_id, id) ON DELETE CASCADE
);

-- Thresholds and starter price lists from the retepromo-shop2 customization seeders.
INSERT INTO print_tiers (minimum) VALUES (1),(10),(20),(30),(40),(50),(100),(200),(500),(1000);
INSERT INTO print_codes (code, name) VALUES ('A1','T-shirt'),('A2','Polo'),('A3','Felpe'),('A4','Canotte');
INSERT INTO print_types (name, sort_order, supports_format) VALUES
    ('Serigrafia 1 colore', 10, true),
    ('Serigrafia 2 colori', 20, true),
    ('Serigrafia 3 colori', 30, true),
    ('Serigrafia 4 colori', 40, true),
    ('Ricamo', 50, false),
    ('Stampa Digitale', 60, false),
    ('Stampa UV', 70, false),
    ('Stampa DTF Quadricromia', 80, false),
    ('Laser', 90, false);
INSERT INTO print_positions (name, code, sort_order, a3_percent_bp) VALUES
    ('Lato Cuore', '001', 10, NULL),
    ('Lato Destro', '002', 20, NULL),
    ('Fronte', '003', 30, 1000),
    ('Retro', '004', 40, 1000),
    ('Manica Sinistra', '005', 50, NULL),
    ('Manica Destra', '006', 60, NULL),
    ('Sottocollo', '007', 70, NULL),
    ('Gamba Destra', '008', 80, NULL),
    ('Gamba Sinistra', '009', 90, NULL),
    ('Pandetta Calendario', '010', 100, NULL),
    ('Etichetta', '011', 100, NULL);
WITH matrix(code, technique, position, cents) AS (VALUES
    ('A1', 'Serigrafia 1 colore', 'Lato Cuore', ARRAY[150, 140, 130, 120, 110, 100, 90, 80, 70, 60]),
    ('A1', 'Serigrafia 1 colore', 'Lato Destro', ARRAY[150, 140, 130, 120, 110, 100, 90, 80, 70, 60]),
    ('A1', 'Serigrafia 1 colore', 'Fronte', ARRAY[250, 230, 210, 190, 170, 150, 130, 110, 90, 70]),
    ('A1', 'Serigrafia 1 colore', 'Retro', ARRAY[250, 230, 210, 190, 170, 150, 130, 110, 90, 70]),
    ('A1', 'Serigrafia 1 colore', 'Sottocollo', ARRAY[120, 110, 100, 90, 80, 70, 60, 50, 40, 30]),
    ('A1', 'Serigrafia 2 colori', 'Lato Cuore', ARRAY[200, 180, 160, 140, 120, 100, 80, 60, 50, 40]),
    ('A1', 'Serigrafia 2 colori', 'Lato Destro', ARRAY[200, 180, 160, 140, 120, 100, 80, 60, 50, 40]),
    ('A1', 'Serigrafia 2 colori', 'Fronte', ARRAY[350, 320, 290, 260, 230, 200, 170, 140, 110, 80]),
    ('A1', 'Serigrafia 2 colori', 'Retro', ARRAY[350, 320, 290, 260, 230, 200, 170, 140, 110, 80]),
    ('A1', 'Serigrafia 2 colori', 'Sottocollo', ARRAY[180, 160, 140, 120, 100, 80, 60, 40, 30, 20]),
    ('A1', 'Serigrafia 2 colori', 'Manica Sinistra', ARRAY[150, 130, 110, 90, 70, 50, 40, 30, 25, 20]),
    ('A1', 'Serigrafia 2 colori', 'Manica Destra', ARRAY[150, 130, 110, 90, 70, 50, 40, 30, 25, 20]),
    ('A1', 'Serigrafia 2 colori', 'Etichetta', ARRAY[80, 70, 60, 50, 40, 30, 25, 20, 15, 10]),
    ('A1', 'Serigrafia 3 colori', 'Fronte', ARRAY[450, 410, 370, 330, 290, 250, 210, 170, 130, 90]),
    ('A1', 'Serigrafia 3 colori', 'Retro', ARRAY[450, 410, 370, 330, 290, 250, 210, 170, 130, 90]),
    ('A1', 'Serigrafia 4 colori', 'Fronte', ARRAY[550, 500, 450, 400, 350, 300, 250, 200, 150, 100]),
    ('A1', 'Serigrafia 4 colori', 'Retro', ARRAY[550, 500, 450, 400, 350, 300, 250, 200, 150, 100]),
    ('A1', 'Ricamo', 'Lato Cuore', ARRAY[300, 280, 260, 240, 220, 200, 180, 160, 140, 120]),
    ('A1', 'Ricamo', 'Lato Destro', ARRAY[300, 280, 260, 240, 220, 200, 180, 160, 140, 120]),
    ('A1', 'Stampa Digitale', 'Lato Cuore', ARRAY[250, 230, 210, 190, 170, 150, 130, 110, 90, 70]),
    ('A1', 'Stampa Digitale', 'Lato Destro', ARRAY[250, 230, 210, 190, 170, 150, 130, 110, 90, 70]),
    ('A1', 'Stampa Digitale', 'Fronte', ARRAY[400, 370, 340, 310, 280, 250, 220, 190, 160, 130]),
    ('A1', 'Stampa Digitale', 'Retro', ARRAY[400, 370, 340, 310, 280, 250, 220, 190, 160, 130]),
    ('A1', 'Stampa Digitale', 'Sottocollo', ARRAY[200, 180, 160, 140, 120, 100, 80, 60, 40, 30]),
    ('A1', 'Stampa Digitale', 'Etichetta', ARRAY[150, 130, 110, 90, 70, 50, 40, 30, 25, 20]),
    ('A1', 'Stampa DTF Quadricromia', 'Lato Cuore', ARRAY[220, 200, 180, 160, 140, 120, 100, 80, 60, 50]),
    ('A1', 'Stampa DTF Quadricromia', 'Lato Destro', ARRAY[220, 200, 180, 160, 140, 120, 100, 80, 60, 50]),
    ('A1', 'Stampa DTF Quadricromia', 'Fronte', ARRAY[350, 320, 290, 260, 230, 200, 170, 140, 110, 80]),
    ('A1', 'Stampa DTF Quadricromia', 'Retro', ARRAY[350, 320, 290, 260, 230, 200, 170, 140, 110, 80]),
    ('A1', 'Stampa DTF Quadricromia', 'Sottocollo', ARRAY[180, 160, 140, 120, 100, 80, 60, 40, 30, 25]),
    ('A2', 'Serigrafia 1 colore', 'Lato Cuore', ARRAY[160, 150, 140, 130, 120, 110, 100, 90, 80, 70]),
    ('A2', 'Serigrafia 1 colore', 'Lato Destro', ARRAY[160, 150, 140, 130, 120, 110, 100, 90, 80, 70]),
    ('A2', 'Serigrafia 1 colore', 'Fronte', ARRAY[270, 250, 230, 210, 190, 170, 150, 130, 110, 90]),
    ('A2', 'Serigrafia 1 colore', 'Retro', ARRAY[270, 250, 230, 210, 190, 170, 150, 130, 110, 90]),
    ('A2', 'Serigrafia 1 colore', 'Sottocollo', ARRAY[130, 120, 110, 100, 90, 80, 70, 60, 50, 40]),
    ('A2', 'Serigrafia 2 colori', 'Lato Cuore', ARRAY[210, 190, 170, 150, 130, 110, 90, 70, 60, 50]),
    ('A2', 'Serigrafia 2 colori', 'Lato Destro', ARRAY[210, 190, 170, 150, 130, 110, 90, 70, 60, 50]),
    ('A2', 'Serigrafia 2 colori', 'Fronte', ARRAY[370, 340, 310, 280, 250, 220, 190, 160, 130, 100]),
    ('A2', 'Serigrafia 2 colori', 'Retro', ARRAY[370, 340, 310, 280, 250, 220, 190, 160, 130, 100]),
    ('A2', 'Serigrafia 2 colori', 'Sottocollo', ARRAY[190, 170, 150, 130, 110, 90, 70, 50, 40, 30]),
    ('A2', 'Serigrafia 2 colori', 'Manica Sinistra', ARRAY[160, 140, 120, 100, 80, 60, 50, 40, 35, 30]),
    ('A2', 'Serigrafia 2 colori', 'Manica Destra', ARRAY[160, 140, 120, 100, 80, 60, 50, 40, 35, 30]),
    ('A2', 'Serigrafia 2 colori', 'Etichetta', ARRAY[90, 80, 70, 60, 50, 40, 35, 30, 25, 20]),
    ('A2', 'Serigrafia 3 colori', 'Fronte', ARRAY[470, 430, 390, 350, 310, 270, 230, 190, 150, 110]),
    ('A2', 'Serigrafia 3 colori', 'Retro', ARRAY[470, 430, 390, 350, 310, 270, 230, 190, 150, 110]),
    ('A2', 'Serigrafia 4 colori', 'Fronte', ARRAY[570, 520, 470, 420, 370, 320, 270, 220, 170, 120]),
    ('A2', 'Serigrafia 4 colori', 'Retro', ARRAY[570, 520, 470, 420, 370, 320, 270, 220, 170, 120]),
    ('A2', 'Ricamo', 'Lato Cuore', ARRAY[320, 300, 280, 260, 240, 220, 200, 180, 160, 140]),
    ('A2', 'Ricamo', 'Lato Destro', ARRAY[320, 300, 280, 260, 240, 220, 200, 180, 160, 140]),
    ('A2', 'Stampa Digitale', 'Lato Cuore', ARRAY[270, 250, 230, 210, 190, 170, 150, 130, 110, 90]),
    ('A2', 'Stampa Digitale', 'Lato Destro', ARRAY[270, 250, 230, 210, 190, 170, 150, 130, 110, 90]),
    ('A2', 'Stampa Digitale', 'Fronte', ARRAY[420, 390, 360, 330, 300, 270, 240, 210, 180, 150]),
    ('A2', 'Stampa Digitale', 'Retro', ARRAY[420, 390, 360, 330, 300, 270, 240, 210, 180, 150]),
    ('A2', 'Stampa Digitale', 'Sottocollo', ARRAY[220, 200, 180, 160, 140, 120, 100, 80, 60, 50]),
    ('A2', 'Stampa Digitale', 'Etichetta', ARRAY[170, 150, 130, 110, 90, 70, 60, 50, 45, 40]),
    ('A2', 'Stampa DTF Quadricromia', 'Lato Cuore', ARRAY[240, 220, 200, 180, 160, 140, 120, 100, 80, 70]),
    ('A2', 'Stampa DTF Quadricromia', 'Lato Destro', ARRAY[240, 220, 200, 180, 160, 140, 120, 100, 80, 70]),
    ('A2', 'Stampa DTF Quadricromia', 'Fronte', ARRAY[370, 340, 310, 280, 250, 220, 190, 160, 130, 100]),
    ('A2', 'Stampa DTF Quadricromia', 'Retro', ARRAY[370, 340, 310, 280, 250, 220, 190, 160, 130, 100]),
    ('A2', 'Stampa DTF Quadricromia', 'Sottocollo', ARRAY[200, 180, 160, 140, 120, 100, 80, 60, 50, 45]),
    ('A3', 'Serigrafia 1 colore', 'Lato Cuore', ARRAY[180, 170, 160, 150, 140, 130, 120, 110, 100, 90]),
    ('A3', 'Serigrafia 1 colore', 'Lato Destro', ARRAY[180, 170, 160, 150, 140, 130, 120, 110, 100, 90]),
    ('A3', 'Serigrafia 1 colore', 'Fronte', ARRAY[300, 280, 260, 240, 220, 200, 180, 160, 140, 120]),
    ('A3', 'Serigrafia 1 colore', 'Retro', ARRAY[300, 280, 260, 240, 220, 200, 180, 160, 140, 120]),
    ('A3', 'Serigrafia 1 colore', 'Manica Sinistra', ARRAY[170, 150, 130, 110, 90, 70, 60, 50, 45, 40]),
    ('A3', 'Serigrafia 1 colore', 'Manica Destra', ARRAY[170, 150, 130, 110, 90, 70, 60, 50, 45, 40]),
    ('A3', 'Serigrafia 1 colore', 'Sottocollo', ARRAY[150, 140, 130, 120, 110, 100, 90, 80, 70, 60]),
    ('A3', 'Serigrafia 1 colore', 'Etichetta', ARRAY[100, 90, 80, 70, 60, 50, 45, 40, 35, 30]),
    ('A3', 'Serigrafia 2 colori', 'Lato Cuore', ARRAY[230, 210, 190, 170, 150, 130, 110, 90, 80, 70]),
    ('A3', 'Serigrafia 2 colori', 'Lato Destro', ARRAY[230, 210, 190, 170, 150, 130, 110, 90, 80, 70]),
    ('A3', 'Serigrafia 2 colori', 'Fronte', ARRAY[400, 370, 340, 310, 280, 250, 220, 190, 160, 130]),
    ('A3', 'Serigrafia 2 colori', 'Retro', ARRAY[400, 370, 340, 310, 280, 250, 220, 190, 160, 130]),
    ('A3', 'Serigrafia 2 colori', 'Manica Sinistra', ARRAY[180, 160, 140, 120, 100, 80, 70, 60, 55, 50]),
    ('A3', 'Serigrafia 2 colori', 'Manica Destra', ARRAY[180, 160, 140, 120, 100, 80, 70, 60, 55, 50]),
    ('A3', 'Serigrafia 2 colori', 'Sottocollo', ARRAY[210, 190, 170, 150, 130, 110, 90, 70, 60, 50]),
    ('A3', 'Serigrafia 2 colori', 'Etichetta', ARRAY[110, 100, 90, 80, 70, 60, 55, 50, 45, 40]),
    ('A3', 'Serigrafia 3 colori', 'Fronte', ARRAY[500, 460, 420, 380, 340, 300, 260, 220, 180, 140]),
    ('A3', 'Serigrafia 3 colori', 'Retro', ARRAY[500, 460, 420, 380, 340, 300, 260, 220, 180, 140]),
    ('A3', 'Serigrafia 4 colori', 'Fronte', ARRAY[600, 550, 500, 450, 400, 350, 300, 250, 200, 150]),
    ('A3', 'Serigrafia 4 colori', 'Retro', ARRAY[600, 550, 500, 450, 400, 350, 300, 250, 200, 150]),
    ('A3', 'Ricamo', 'Lato Cuore', ARRAY[350, 330, 310, 290, 270, 250, 230, 210, 190, 170]),
    ('A3', 'Ricamo', 'Lato Destro', ARRAY[350, 330, 310, 290, 270, 250, 230, 210, 190, 170]),
    ('A3', 'Stampa Digitale', 'Lato Cuore', ARRAY[300, 280, 260, 240, 220, 200, 180, 160, 140, 120]),
    ('A3', 'Stampa Digitale', 'Lato Destro', ARRAY[300, 280, 260, 240, 220, 200, 180, 160, 140, 120]),
    ('A3', 'Stampa Digitale', 'Fronte', ARRAY[450, 420, 390, 360, 330, 300, 270, 240, 210, 180]),
    ('A3', 'Stampa Digitale', 'Retro', ARRAY[450, 420, 390, 360, 330, 300, 270, 240, 210, 180]),
    ('A3', 'Stampa Digitale', 'Manica Sinistra', ARRAY[220, 200, 180, 160, 140, 120, 100, 80, 70, 60]),
    ('A3', 'Stampa Digitale', 'Manica Destra', ARRAY[220, 200, 180, 160, 140, 120, 100, 80, 70, 60]),
    ('A3', 'Stampa Digitale', 'Sottocollo', ARRAY[250, 230, 210, 190, 170, 150, 130, 110, 90, 70]),
    ('A3', 'Stampa Digitale', 'Etichetta', ARRAY[200, 180, 160, 140, 120, 100, 90, 80, 75, 70]),
    ('A3', 'Stampa DTF Quadricromia', 'Lato Cuore', ARRAY[270, 250, 230, 210, 190, 170, 150, 130, 110, 90]),
    ('A3', 'Stampa DTF Quadricromia', 'Lato Destro', ARRAY[270, 250, 230, 210, 190, 170, 150, 130, 110, 90]),
    ('A3', 'Stampa DTF Quadricromia', 'Fronte', ARRAY[400, 370, 340, 310, 280, 250, 220, 190, 160, 130]),
    ('A3', 'Stampa DTF Quadricromia', 'Retro', ARRAY[400, 370, 340, 310, 280, 250, 220, 190, 160, 130]),
    ('A3', 'Stampa DTF Quadricromia', 'Manica Sinistra', ARRAY[200, 180, 160, 140, 120, 100, 80, 70, 65, 60]),
    ('A3', 'Stampa DTF Quadricromia', 'Manica Destra', ARRAY[200, 180, 160, 140, 120, 100, 80, 70, 65, 60]),
    ('A3', 'Stampa DTF Quadricromia', 'Sottocollo', ARRAY[230, 210, 190, 170, 150, 130, 110, 90, 80, 70]),
    ('A3', 'Stampa DTF Quadricromia', 'Etichetta', ARRAY[180, 160, 140, 120, 100, 80, 70, 60, 55, 50]),
    ('A4', 'Serigrafia 1 colore', 'Lato Cuore', ARRAY[130, 120, 110, 100, 90, 80, 70, 60, 50, 40]),
    ('A4', 'Serigrafia 1 colore', 'Lato Destro', ARRAY[130, 120, 110, 100, 90, 80, 70, 60, 50, 40]),
    ('A4', 'Serigrafia 1 colore', 'Fronte', ARRAY[220, 200, 180, 160, 140, 120, 100, 80, 60, 50]),
    ('A4', 'Serigrafia 1 colore', 'Sottocollo', ARRAY[100, 90, 80, 70, 60, 50, 40, 30, 25, 20]),
    ('A4', 'Serigrafia 2 colori', 'Lato Cuore', ARRAY[180, 160, 140, 120, 100, 80, 60, 50, 40, 30]),
    ('A4', 'Serigrafia 2 colori', 'Lato Destro', ARRAY[180, 160, 140, 120, 100, 80, 60, 50, 40, 30]),
    ('A4', 'Serigrafia 2 colori', 'Fronte', ARRAY[320, 290, 260, 230, 200, 170, 140, 110, 80, 60]),
    ('A4', 'Serigrafia 2 colori', 'Sottocollo', ARRAY[160, 140, 120, 100, 80, 60, 40, 30, 25, 20]),
    ('A4', 'Serigrafia 3 colori', 'Fronte', ARRAY[420, 380, 340, 300, 260, 220, 180, 140, 100, 70]),
    ('A4', 'Serigrafia 3 colori', 'Retro', ARRAY[420, 380, 340, 300, 260, 220, 180, 140, 100, 70]),
    ('A4', 'Serigrafia 4 colori', 'Fronte', ARRAY[520, 470, 420, 370, 320, 270, 220, 170, 120, 80]),
    ('A4', 'Serigrafia 4 colori', 'Retro', ARRAY[520, 470, 420, 370, 320, 270, 220, 170, 120, 80]),
    ('A4', 'Ricamo', 'Lato Cuore', ARRAY[280, 260, 240, 220, 200, 180, 160, 140, 120, 100]),
    ('A4', 'Ricamo', 'Lato Destro', ARRAY[280, 260, 240, 220, 200, 180, 160, 140, 120, 100]),
    ('A4', 'Stampa Digitale', 'Lato Cuore', ARRAY[230, 210, 190, 170, 150, 130, 110, 90, 70, 60]),
    ('A4', 'Stampa Digitale', 'Lato Destro', ARRAY[230, 210, 190, 170, 150, 130, 110, 90, 70, 60]),
    ('A4', 'Stampa Digitale', 'Fronte', ARRAY[380, 350, 320, 290, 260, 230, 200, 170, 140, 110]),
    ('A4', 'Stampa Digitale', 'Retro', ARRAY[380, 350, 320, 290, 260, 230, 200, 170, 140, 110]),
    ('A4', 'Stampa Digitale', 'Sottocollo', ARRAY[180, 160, 140, 120, 100, 80, 60, 40, 30, 25]),
    ('A4', 'Stampa DTF Quadricromia', 'Lato Cuore', ARRAY[200, 180, 160, 140, 120, 100, 80, 60, 50, 40]),
    ('A4', 'Stampa DTF Quadricromia', 'Lato Destro', ARRAY[200, 180, 160, 140, 120, 100, 80, 60, 50, 40]),
    ('A4', 'Stampa DTF Quadricromia', 'Fronte', ARRAY[330, 300, 270, 240, 210, 180, 150, 120, 90, 70]),
    ('A4', 'Stampa DTF Quadricromia', 'Retro', ARRAY[330, 300, 270, 240, 210, 180, 150, 120, 90, 70]),
    ('A4', 'Stampa DTF Quadricromia', 'Sottocollo', ARRAY[160, 140, 120, 100, 80, 60, 50, 40, 35, 30])
), combinations AS (
    INSERT INTO print_combinations (code_id, type_id, position_id)
    SELECT c.id, t.id, p.id FROM matrix m
    JOIN print_codes c ON c.code=m.code JOIN print_types t ON t.name=m.technique JOIN print_positions p ON p.name=m.position
    RETURNING id, code_id, type_id, position_id
), tiers AS (SELECT id, row_number() OVER (ORDER BY minimum) AS n FROM print_tiers)
INSERT INTO print_prices (combination_id, tier_id, unit_cents)
SELECT b.id, tiers.id, m.cents[tiers.n] FROM combinations b
JOIN print_codes c ON c.id=b.code_id JOIN print_types t ON t.id=b.type_id JOIN print_positions p ON p.id=b.position_id
JOIN matrix m ON (m.code,m.technique,m.position)=(c.code,t.name,p.name) CROSS JOIN tiers;

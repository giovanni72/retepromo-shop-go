-- Synthetic Koala catalog for TestKoalaMySQLImportCrossesPagesAndReusesReceipts.
CREATE TABLE ko_language(language_id BIGINT PRIMARY KEY, code VARCHAR(20));
CREATE TABLE ko_manufacturer(manufacturer_id BIGINT PRIMARY KEY, name VARCHAR(120));
CREATE TABLE ko_product(product_id BIGINT PRIMARY KEY, manufacturer_id BIGINT, model VARCHAR(64), sku VARCHAR(64), price DECIMAL(15,4), quantity INT, minimum INT, packs INT, product_type VARCHAR(24), INDEX(manufacturer_id,product_id));
CREATE TABLE ko_product_description(product_id BIGINT, language_id BIGINT, name VARCHAR(120), description TEXT, PRIMARY KEY(product_id,language_id));
CREATE TABLE ko_product_configurable(product_configurable_id BIGINT PRIMARY KEY, product_id BIGINT, sku VARCHAR(64), color VARCHAR(80), size VARCHAR(80), price DECIMAL(15,4), quantity INT, status TINYINT, INDEX(product_id, product_configurable_id));
INSERT INTO ko_language VALUES (91,'it-IT'),(12,'en_GB'),(3,'fr-fr');
INSERT INTO ko_manufacturer VALUES (1,'Marchio sorgente'),(2,'Altro marchio');
INSERT INTO ko_product VALUES (1,1,'K-SINGLE','K-SINGLE',4.9960,0,2,3,'configurable'),(2,1,'K-BUNDLE','K-BUNDLE',5.0000,1,1,1,'bundle'),(900,2,'K-OTHER','K-OTHER',1.0000,1,1,1,'simple');
INSERT INTO ko_product_description VALUES (1,91,'Giacca &amp; dettagli','&lt;table&gt;&lt;tr&gt;&lt;td&gt;50&lt;/td&gt;&lt;/tr&gt;&lt;/table&gt;&lt;script&gt;evil()&lt;/script&gt;&lt;img src="https://source.example/a.jpg"&gt;'),(1,12,'Jacket','Note in English'),(1,3,'Veste','Fiche en français'),(2,91,'Kit prodotto',''),(900,91,'Non importare','');
INSERT INTO ko_product_configurable VALUES (1,1,'K-SINGLE','Rosso','S',4.9960,7,1);

INSERT INTO ko_product VALUES
    (3,1,'K-3','K-3',9.9900,0,1,1,'simple'),
    (4,1,'K-4','K-4',9.9900,1,1,1,'simple'),
    (5,1,'K-5','K-5',9.9900,2,1,1,'simple'),
    (6,1,'K-6','K-6',9.9900,3,1,1,'simple'),
    (7,1,'K-7','K-7',9.9900,4,1,1,'simple'),
    (8,1,'K-8','K-8',9.9900,5,1,1,'simple'),
    (9,1,'K-9','K-9',9.9900,6,1,1,'simple'),
    (10,1,'K-10','K-10',9.9900,7,1,1,'simple'),
    (11,1,'K-11','K-11',9.9900,8,1,1,'simple'),
    (12,1,'K-12','K-12',9.9900,9,1,1,'simple'),
    (13,1,'K-13','K-13',9.9900,10,1,1,'simple'),
    (14,1,'K-14','K-14',9.9900,11,1,1,'simple'),
    (15,1,'K-15','K-15',9.9900,12,1,1,'simple'),
    (16,1,'K-16','K-16',9.9900,13,1,1,'simple'),
    (17,1,'K-17','K-17',9.9900,14,1,1,'simple'),
    (18,1,'K-18','K-18',9.9900,15,1,1,'simple'),
    (19,1,'K-19','K-19',9.9900,16,1,1,'simple'),
    (20,1,'K-20','K-20',9.9900,17,1,1,'simple'),
    (21,1,'K-21','K-21',9.9900,18,1,1,'simple'),
    (22,1,'K-22','K-22',9.9900,19,1,1,'simple'),
    (23,1,'K-23','K-23',9.9900,20,1,1,'simple');
INSERT INTO ko_product_description VALUES
    (3,91,'Articolo 3',''),
    (4,91,'Articolo 4',''),
    (5,91,'Articolo 5',''),
    (6,91,'Articolo 6',''),
    (7,91,'Articolo 7',''),
    (8,91,'Articolo 8',''),
    (9,91,'Articolo 9',''),
    (10,91,'Articolo 10',''),
    (11,91,'Articolo 11',''),
    (12,91,'Articolo 12',''),
    (13,91,'Articolo 13',''),
    (14,91,'Articolo 14',''),
    (15,91,'Articolo 15',''),
    (16,91,'Articolo 16',''),
    (17,91,'Articolo 17',''),
    (18,91,'Articolo 18',''),
    (19,91,'Articolo 19',''),
    (20,91,'Articolo 20',''),
    (21,91,'Articolo 21',''),
    (22,91,'Articolo 22',''),
    (23,91,'Articolo 23','');

-- Brand 2 exercises FTPS independently of the catalog paging fixture.
ALTER TABLE ko_product ADD COLUMN image VARCHAR(512);
ALTER TABLE ko_product_configurable ADD COLUMN image VARCHAR(512);
CREATE TABLE ko_product_image(product_image_id BIGINT PRIMARY KEY, product_id BIGINT, image VARCHAR(512), sort_order INT, INDEX(product_id, sort_order, product_image_id));
UPDATE ko_product SET product_type = 'configurable', image = 'catalog/other-brand/base/front.png' WHERE product_id = 900;
INSERT INTO ko_product (product_id,manufacturer_id,model,sku,price,quantity,minimum,packs,product_type,image) VALUES
    (901,2,'K-SHARED','K-SHARED',1.0000,1,1,1,'simple','catalog/other-brand/base/front.png'),
    (902,2,'K-BAD-IMAGE','K-BAD-IMAGE',1.0000,1,1,1,'simple','catalog/other-brand/base/bad.png'),
    (903,2,'K-UNSAFE-PATH','K-UNSAFE-PATH',1.0000,1,1,1,'simple','catalog/../forbidden.png');
INSERT INTO ko_product_description VALUES (901,91,'Foto condivisa',''),(902,91,'Foto non valida',''),(903,91,'Percorso non valido','');
INSERT INTO ko_product_configurable VALUES
    (9001,900,'K-OTHER','Rosso','',4.0000,7,1,'catalog/other-brand/variants/rosso.png'),
    (9002,900,'K-OTHER-BLU','Blu','',4.0000,7,1,'catalog/other-brand/variants/assente.png');
INSERT INTO ko_product_image VALUES
    (1,900,'catalog/other-brand/base/front.png',0),
    (2,900,'catalog/other-brand/base/alternate #1.png',1),
    (3,900,'catalog/other-brand/base/alternate #1.png',2);

ALTER TABLE ko_manufacturer ADD COLUMN image VARCHAR(512);
UPDATE ko_manufacturer SET image = 'catalog/brand/marchio.png' WHERE manufacturer_id = 1;
UPDATE ko_manufacturer SET image = 'catalog/brand/non-presente.png' WHERE manufacturer_id = 2;
INSERT INTO ko_manufacturer VALUES (3,'Doppione',''), (4,'Marchio guasto','catalog/other-brand/base/bad.png');
CREATE TABLE ko_category(category_id BIGINT PRIMARY KEY, parent_id BIGINT, sort_order INT, status TINYINT);
CREATE TABLE ko_category_description(category_id BIGINT, language_id BIGINT, name VARCHAR(120), description TEXT, PRIMARY KEY(category_id,language_id));
INSERT INTO ko_category VALUES (11,90,5,0), (90,0,2,1), (91,0,8,1);
INSERT INTO ko_category_description VALUES
    (11,91,'Felpe','&lt;p&gt;Per tutte le stagioni&lt;/p&gt;'), (11,12,'Sweatshirts','For all seasons'),
    (90,91,'Abbigliamento &amp; accessori','Descrizione sorgente'), (90,12,'Clothing &amp; accessories','Source description'),
    (91,91,'Abbigliamento &amp; accessori','Seconda radice'), (91,12,'Clothing &amp; accessories','Second root');
CREATE TABLE ko_manufacturer_color(manufacturer_color_id BIGINT PRIMARY KEY, manufacturer_id BIGINT, name VARCHAR(255), code VARCHAR(255), hex_color VARCHAR(255));
INSERT INTO ko_manufacturer_color VALUES
    (1,1,'Rosso','R1','["#C8102E"]'), (2,1,'Leopardato','','["leopardato.jpg"]');

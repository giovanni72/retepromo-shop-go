-- Repeatable catalogue for the anonymous header search benchmark, on an empty test database.
INSERT INTO catalog_brands(id,name,slug) VALUES(801,'Russell','russell'),(802,'Nord','nord');
INSERT INTO catalog_categories(id,name,slug) VALUES(801,'Borracce sportive','borracce-sportive'),(802,'Abbigliamento','abbigliamento');
INSERT INTO catalog_options(id,name,kind) VALUES(801,'Colore','color'),(802,'Taglia','list');
INSERT INTO catalog_option_values(id,option_id,name) VALUES (801,801,'Blu'),(802,801,'Rosso'),(803,801,'Bianco'),(804,801,'Nero'),
(805,802,'S'),(806,802,'M'),(807,802,'L'),(808,802,'XL');
INSERT INTO catalog_brand_colors(value_id,code,hex_codes) VALUES(801,'BL','["#000080"]'),(802,'RO','["#ff0000"]'),(803,'BI','["#ffffff"]'),(804,'NE','["#000000"]');
INSERT INTO catalog_products(id,name,model,slug,description,brand_id,tax_class_id,price_cents,manage_stock,minimum_quantity,packs,status)
SELECT n, title||' '||n,code||'-'||n,'item-'||n,details,CASE WHEN n%24 BETWEEN 1 AND 12 THEN 801 ELSE 802 END,1,100+n,true,5,3,'published'
FROM (VALUES
 (0,'Borraccia termica','BT','Borraccia in acciaio da 500 ml'),
 (1,'BORRACCE - Tracolla','TR','Portaborraccia in neoprene'),
 (2,'T-shirt Basic','TS','100% cotone da 180 g/m²'),
 (3,'PENNE - Zenith','PN','Penna a sfera in metallo'),
 (4,'Felpa Classic','FE','Felpa con cappuccio in cotone'),
 (5,'Astuccio per penne','AS','Portapenne in tessuto'),
 (6,'Shopper','SH','Borsa spesa in cotone naturale'),
 (7,'Zaino sportivo','ZA','Zaino porta PC con rivestimento'),
 (8,'Batteria portatile','PB','Caricatore da 10000 mAh'),
 (9,'Custodia','CU','Per borraccia termica in acciaio'),
 (10,'Chiavetta USB','US','Memoria da 16 GB'),
 (11,'Borraccia sportiva','BS','Borraccia in alluminio da 750ml')
) p(k,title,code,details) CROSS JOIN generate_series(1,1728) n WHERE (n-1)%12=k;
INSERT INTO catalog_product_categories(product_id,category_id) SELECT id,CASE WHEN model LIKE 'TS-%' OR model LIKE 'FE-%' THEN 802 ELSE 801 END FROM catalog_products WHERE left(model,2) IN ('TS','FE','BS','BT');
INSERT INTO catalog_product_options(product_id,option_id,position) SELECT id,opt,pos FROM catalog_products CROSS JOIN (VALUES(801,1),(802,2)) o(opt,pos);
INSERT INTO catalog_variants(product_id,sku,value_ids,price_cents,stock,active)
SELECT id,model||'-'||c||'-'||s,jsonb_build_array(c,s),price_cents,
CASE WHEN c=801 AND (id%24<13 OR s=808) THEN 5 ELSE 100 END,true
FROM catalog_products CROSS JOIN generate_series(801,804) c CROSS JOIN generate_series(805,808) s;
INSERT INTO catalog_variant_values(variant_id,value_id) SELECT id,jsonb_array_elements_text(value_ids)::bigint FROM catalog_variants;
ANALYZE catalog_products;
ANALYZE catalog_product_options;
ANALYZE catalog_variants;
ANALYZE catalog_product_colors;

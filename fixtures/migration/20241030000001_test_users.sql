-- +goose Up
-- +goose StatementBegin

-- Create test users with hashed passwords
-- Roles: 1 = User, 2 = Moderator, 3 = Admin
INSERT INTO "public"."user" ("id", "first_name", "last_name", "email", "role", "password", "email_verified", "email_verified_at", "otp_enabled", "current_sign_in_at", "last_sign_in_at", "current_sign_in_ip", "last_sign_in_ip", "created_at", "updated_at") VALUES 
-- Administrator (role 3)
('ebf1ee29-ef5a-4aa9-8e7a-121fbcfc90bc', 'Admin', 'User', 'admin@firmisto.local', 3, '$2a$04$OMbrej2usZtu4/XD1sCIg.JlctLQN54LzYBEW9sk72Hw75ikEOf2W', true, NOW(), false, NOW(), NOW(), '127.0.0.1', '127.0.0.1', NOW(), NOW()),
-- Regular User 1 (role 1)
('ef3a3b04-4d81-40a7-a387-cc572f68e23d', 'User', 'One', 'user1@firmisto.local', 1, '$2a$04$OBX2Zs7g3N4Xk4RpHkgJEuYXhUg08UfwphA3SmUgqqxKB0UDEyLZi', true, NOW(), false, NOW(), NOW(), '127.0.0.1', '127.0.0.1', NOW(), NOW()),
-- Regular User 2 (role 1)
('b57349ba-8ce0-4606-a87b-c20a2848a0b2', 'User', 'Two', 'user2@firmisto.local', 1, '$2a$04$IDL5W8KYQJjpx/XAAvWw7.Rc0ZFPNl8wonpJQ.5xKL6ViPERs0g12', true, NOW(), false, NOW(), NOW(), '127.0.0.1', '127.0.0.1', NOW(), NOW()),
-- Company user (role 3)
('3a3a7b08-61de-4448-8440-35dc589c51db', 'Firsname', 'Lastname', 'company@firmisto.local', 3, 'password', false, NULL, false, NOW(), NOW(), '127.0.0.1', '127.0.0.1', NOW(), NOW());

-- Create the personal organizations of the test users
INSERT INTO "public"."organization" ("id", "name", "timezone", "locale", "personal_user_id") VALUES 
('19ecfd4a-caf1-4ac9-91d7-21973fc9de31', 'Admin Account', 'UTC', 'en-US', 'ebf1ee29-ef5a-4aa9-8e7a-121fbcfc90bc'),
('375507c0-2d39-4d80-915a-6e89522915a7', 'User1 Account', 'UTC', 'en-US', 'ef3a3b04-4d81-40a7-a387-cc572f68e23d'),
('c53aed39-0f8e-4926-843e-84db4a48de5c', 'User2 Account', 'UTC', 'en-US', 'b57349ba-8ce0-4606-a87b-c20a2848a0b2'),
('12a57fea-3870-4ea5-bfe6-76f0741da2b3', 'CompanyName', 'London', 'en-GB', '3a3a7b08-61de-4448-8440-35dc589c51db');

INSERT INTO "public"."organization_member" ("organization_id", "user_id", "role")
SELECT "id", "personal_user_id", 'owner' FROM "public"."organization" WHERE "personal_user_id" IS NOT NULL;

-- Create default template folders for the organizations
INSERT INTO "public"."template_folder" ("id", "name", "organization_id", "created_at", "updated_at") VALUES 
('765761bc-e27c-49de-9f4f-c8463bee2eb6', 'Default', '19ecfd4a-caf1-4ac9-91d7-21973fc9de31', NOW(), NOW()),
('263eca4f-47c4-4504-a3a5-0fa4c788f14d', 'Default', '375507c0-2d39-4d80-915a-6e89522915a7', NOW(), NOW()),
('c240a05b-e481-4941-b758-c26ce058dead', 'Default', 'c53aed39-0f8e-4926-843e-84db4a48de5c', NOW(), NOW()),
('2ab2d0fd-f331-4e12-a837-0c4cb3376fe7', 'Default', '12a57fea-3870-4ea5-bfe6-76f0741da2b3', NOW(), NOW());

-- Create example template
INSERT INTO "public"."template" ("id", "organization_id", "folder_id", "slug", "name", "content", "source", "created_at", "updated_at") VALUES 
('00c95859-98ef-42cd-a801-2023b75a9431', '19ecfd4a-caf1-4ac9-91d7-21973fc9de31', NULL, 'YhWszuL56FohQt', 'Example Template', 
'{"version":1,"roles":[{"id":"218c9a2e-be00-491d-bac6-056274eacc72","name":"First Party"},{"id":"ed038c87-efac-44ac-983f-3472c3960026","name":"Second Party"},{"id":"46e3fc52-77bd-4794-92eb-7b515881a146","name":"Third Party"}],"pages":[{"id":"5a18b85d-e581-462c-903d-8ed00432fd39","file_id":"5a18b85d-e581-462c-903d-8ed00432fd39","name":"test1"},{"id":"62ce3aa9-145e-4d56-a58e-b0b0e1afa589","file_id":"62ce3aa9-145e-4d56-a58e-b0b0e1afa589","name":"test2"},{"id":"82255e6c-36f2-4518-b5e6-ed398180842f","file_id":"82255e6c-36f2-4518-b5e6-ed398180842f","name":"test3"}],"fields":[{"id":"4a3955e5-72bc-4f54-8670-7f1b751c7faa","type":"text","role_id":"218c9a2e-be00-491d-bac6-056274eacc72","name":"Text field","required":true,"places":[{"page_id":"62ce3aa9-145e-4d56-a58e-b0b0e1afa589","x":0.06818181818181818,"y":0.4016252642706131,"w":0.2522727272727273,"h":0.1564482029598309}]},{"id":"34874b46-5b2d-443a-a917-47277b2ccaf8","type":"signature","role_id":"218c9a2e-be00-491d-bac6-056274eacc72","name":"First signer","required":true,"look":{"methods":["drawn","typed","upload"]},"places":[{"page_id":"5a18b85d-e581-462c-903d-8ed00432fd39","x":0.07272727272727272,"y":0.1352404862579281,"w":0.2,"h":0.186046511627907}]},{"id":"b5167ed9-bbf5-4756-bd30-0f9b823ed592","type":"signature","role_id":"ed038c87-efac-44ac-983f-3472c3960026","name":"Second signer","required":true,"look":{"methods":["drawn","typed","upload"]},"places":[{"page_id":"5a18b85d-e581-462c-903d-8ed00432fd39","x":0.3931818181818182,"y":0.1204743657505285,"w":0.2,"h":0.186046511627907}]},{"id":"d4036f37-0ed9-426f-ae87-21f9409ca92a","type":"signature","role_id":"46e3fc52-77bd-4794-92eb-7b515881a146","name":"Third signer","required":true,"look":{"methods":["drawn","typed","upload"]},"places":[{"page_id":"5a18b85d-e581-462c-903d-8ed00432fd39","x":0.6818181818181818,"y":0.1141318710359408,"w":0.2,"h":0.186046511627907}]}]}', 
'native', NOW(), NOW());

-- The pages of the template, each with its preview and its thumbnail. The bytes are in fixtures/files,
-- in the layout of the file store.
INSERT INTO "public"."file" ("id", "organization_id", "kind", "parent_id", "backend", "storage_key", "sha256", "size", "mime", "width", "height") VALUES 
('5a18b85d-e581-462c-903d-8ed00432fd39', '19ecfd4a-caf1-4ac9-91d7-21973fc9de31', 'page', NULL, 'local', '19ecfd4a-caf1-4ac9-91d7-21973fc9de31/5a/5a18b85d-e581-462c-903d-8ed00432fd39', '\xfafece7847b43e052507e53191ade7d992863e5a6f3483416017166b22a54638', 3699, 'application/pdf', 595, 842),
('b1f0c7a2-4a3e-4c55-9d5b-6a0f3a1c2e11', '19ecfd4a-caf1-4ac9-91d7-21973fc9de31', 'preview', '5a18b85d-e581-462c-903d-8ed00432fd39', 'local', '19ecfd4a-caf1-4ac9-91d7-21973fc9de31/b1/b1f0c7a2-4a3e-4c55-9d5b-6a0f3a1c2e11', '\x6b83d87c5b7a2b69792bfde788994d34b4644f38da22cc53d52979533ca7380f', 45269, 'image/jpeg', 1400, 1980),
('c2a91d34-7b1f-4e8a-a6c3-9d2e4f5a6b12', '19ecfd4a-caf1-4ac9-91d7-21973fc9de31', 'thumb', '5a18b85d-e581-462c-903d-8ed00432fd39', 'local', '19ecfd4a-caf1-4ac9-91d7-21973fc9de31/c2/c2a91d34-7b1f-4e8a-a6c3-9d2e4f5a6b12', '\xcb71ce8ce881b40e3ab94267567a74a7c77c6e5b4087491033c27758e8f493cb', 1887, 'image/jpeg', 149, 211),
('62ce3aa9-145e-4d56-a58e-b0b0e1afa589', '19ecfd4a-caf1-4ac9-91d7-21973fc9de31', 'page', NULL, 'local', '19ecfd4a-caf1-4ac9-91d7-21973fc9de31/62/62ce3aa9-145e-4d56-a58e-b0b0e1afa589', '\xa17e74108f10d78e557514c01b54cc0dca0dc9bfdbc5d194db538555e283e7e2', 3707, 'application/pdf', 595, 842),
('d3b82e45-8c20-4f9b-b7d4-0e3f5a6b7c13', '19ecfd4a-caf1-4ac9-91d7-21973fc9de31', 'preview', '62ce3aa9-145e-4d56-a58e-b0b0e1afa589', 'local', '19ecfd4a-caf1-4ac9-91d7-21973fc9de31/d3/d3b82e45-8c20-4f9b-b7d4-0e3f5a6b7c13', '\x47bd5f749ac9d7835f6d8d6f3421902248ed511aba1e2fdb63c533b0ceb0f818', 45269, 'image/jpeg', 1400, 1980),
('e4c93f56-9d31-40ac-88e5-1f406b7c8d14', '19ecfd4a-caf1-4ac9-91d7-21973fc9de31', 'thumb', '62ce3aa9-145e-4d56-a58e-b0b0e1afa589', 'local', '19ecfd4a-caf1-4ac9-91d7-21973fc9de31/e4/e4c93f56-9d31-40ac-88e5-1f406b7c8d14', '\x44a24495a78d6f82f6cf45f0bc13665ad58e7d83f2ff68d580dd4e1d78e31a0a', 1699, 'image/jpeg', 149, 211),
('82255e6c-36f2-4518-b5e6-ed398180842f', '19ecfd4a-caf1-4ac9-91d7-21973fc9de31', 'page', NULL, 'local', '19ecfd4a-caf1-4ac9-91d7-21973fc9de31/82/82255e6c-36f2-4518-b5e6-ed398180842f', '\x88d0e7cfd555144f83d80432ce1bc1375600f7e8118aa87497009b5ee06d3d37', 3705, 'application/pdf', 595, 842),
('f5da4067-ae42-41bd-99f6-20517c8d9e15', '19ecfd4a-caf1-4ac9-91d7-21973fc9de31', 'preview', '82255e6c-36f2-4518-b5e6-ed398180842f', 'local', '19ecfd4a-caf1-4ac9-91d7-21973fc9de31/f5/f5da4067-ae42-41bd-99f6-20517c8d9e15', '\xd617b330dae61a305a5cacd7c04a6ae9a0799824e35648d83cfd01d162234a26', 45269, 'image/jpeg', 1400, 1980),
('06eb5178-bf53-42ce-aa07-31628d9eaf16', '19ecfd4a-caf1-4ac9-91d7-21973fc9de31', 'thumb', '82255e6c-36f2-4518-b5e6-ed398180842f', 'local', '19ecfd4a-caf1-4ac9-91d7-21973fc9de31/06/06eb5178-bf53-42ce-aa07-31628d9eaf16', '\x726883bdd1875cc8ebd1513fb893d2a51a26439762b456365cdbcc9afcae8fa8', 1724, 'image/jpeg', 149, 211);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DELETE FROM "public"."file" WHERE id IN (
  '5a18b85d-e581-462c-903d-8ed00432fd39',
  '62ce3aa9-145e-4d56-a58e-b0b0e1afa589',
  '82255e6c-36f2-4518-b5e6-ed398180842f'
); -- previews and thumbnails go with their page

DELETE FROM "public"."template" WHERE id = '00c95859-98ef-42cd-a801-2023b75a9431';

DELETE FROM "public"."template_folder" WHERE id IN (
  '765761bc-e27c-49de-9f4f-c8463bee2eb6',
  '263eca4f-47c4-4504-a3a5-0fa4c788f14d',
  'c240a05b-e481-4941-b758-c26ce058dead',
  '2ab2d0fd-f331-4e12-a837-0c4cb3376fe7'
);

DELETE FROM "public"."user" WHERE id IN (
  'ebf1ee29-ef5a-4aa9-8e7a-121fbcfc90bc',
  'ef3a3b04-4d81-40a7-a387-cc572f68e23d',
  'b57349ba-8ce0-4606-a87b-c20a2848a0b2',
  '3a3a7b08-61de-4448-8440-35dc589c51db'
);

DELETE FROM "public"."organization" WHERE id IN (
  '19ecfd4a-caf1-4ac9-91d7-21973fc9de31',
  '375507c0-2d39-4d80-915a-6e89522915a7',
  'c53aed39-0f8e-4926-843e-84db4a48de5c',
  '12a57fea-3870-4ea5-bfe6-76f0741da2b3'
);

-- +goose StatementEnd

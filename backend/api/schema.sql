-- 在首次业务写入的事务中创建。seq 保留原有顺序，同毫秒内的多条消息也能稳定翻页。
CREATE TABLE market_products (
    seq INTEGER PRIMARY KEY,
    id TEXT NOT NULL UNIQUE CHECK (length(id)>0),
    payload TEXT NOT NULL CHECK (json_extract(payload,'$.id') IS id)
);
CREATE TABLE market_orders (
    seq INTEGER PRIMARY KEY,
    id TEXT NOT NULL UNIQUE CHECK (length(id)>0),
    payload TEXT NOT NULL CHECK (json_extract(payload,'$.id') IS id)
);
CREATE UNIQUE INDEX one_pending_order ON market_orders(json_extract(payload,'$.productId'))
    WHERE json_extract(payload,'$.status')='pending';
CREATE UNIQUE INDEX one_wechat_payment ON market_orders(json_extract(payload,'$.transactionId'))
    WHERE json_extract(payload,'$.transactionId')<>'';
CREATE UNIQUE INDEX one_refund_number ON market_orders(json_extract(payload,'$.refundNo'))
    WHERE json_extract(payload,'$.refundNo')<>'';

CREATE TABLE market_messages (
    seq INTEGER PRIMARY KEY,
    id TEXT NOT NULL UNIQUE CHECK (length(id)>0),
    payload TEXT NOT NULL CHECK (json_extract(payload,'$.id') IS id),
    product TEXT GENERATED ALWAYS AS (json_extract(payload,'$.productId')) VIRTUAL,
    sender TEXT GENERATED ALWAYS AS (json_extract(payload,'$.senderId')) VIRTUAL,
    recipient TEXT GENERATED ALWAYS AS (json_extract(payload,'$.receiverId')) VIRTUAL
);
CREATE INDEX messages_from ON market_messages(sender,product,recipient,seq);
CREATE INDEX messages_to ON market_messages(recipient,product,sender,seq);

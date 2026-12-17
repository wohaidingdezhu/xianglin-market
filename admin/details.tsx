import { useEffect, useRef, useState, type ReactNode } from 'react'
import {
  actions,
  label,
  price,
  sections,
  stamp,
  type Action,
  type Item,
  type Section,
} from './desk'
import { Icon } from './art'

export function Badge({ status }: { status: string }) {
  return <span className={'badge ' + status}>{label(status)}</span>
}
export const imagePath = (src: string) =>
  src.replace(/^\/assets\//, '/ops/images/')
function Modal({
  children,
  close,
  title,
}: {
  children: ReactNode
  close: () => void
  title: string
}) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const dialog = ref.current!
    dialog.showModal()
    return () => dialog.close()
  }, [])
  return (
    <dialog
      ref={ref}
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault()
        close()
      }}
      onClick={(e) => {
        if (e.target === ref.current) close()
      }}
    >
      <div className="modalBody">{children}</div>
    </dialog>
  )
}
function Photo({ src, title }: { src: string; title: string }) {
  const [large, setLarge] = useState(false)
  return (
    <>
      <button
        className="photo"
        onClick={() => setLarge(true)}
        aria-label="查看大图"
      >
        <img className="fill" src={imagePath(src)} alt="" />
        <img src={imagePath(src)} alt={title} />
        <span>
          <Icon name="expand" size={16} />
        </span>
      </button>
      {large && (
        <Modal title={title} close={() => setLarge(false)}>
          <div className="lightbox">
            <img src={imagePath(src)} alt={title} />
            <button
              className="square"
              aria-label="关闭大图"
              onClick={() => setLarge(false)}
            >
              <Icon name="close" />
            </button>
          </div>
        </Modal>
      )}
    </>
  )
}
function Identifier({ title, id }: { title: string; id: string }) {
  const [copied, setCopied] = useState(false)
  const value = useRef<HTMLSpanElement>(null)
  async function copy() {
    try {
      await navigator.clipboard.writeText(id)
      setCopied(true)
      setTimeout(() => setCopied(false), 1700)
    } catch {
      if (value.current) window.getSelection()?.selectAllChildren(value.current)
    }
  }
  return (
    <div className="identifier">
      <span>{title}</span>
      <span ref={value}>{id}</span>
      <button title="复制编号" aria-label="复制编号" onClick={copy}>
        <Icon name={copied ? 'check' : 'copy'} size={16} />
      </button>
    </div>
  )
}

export function Confirm({
  action,
  item,
  preview,
  close,
  submit,
  busy,
  error,
}: {
  action: Action
  item: Item | null
  preview: boolean
  close: () => void
  submit: (reason: string) => void
  busy: boolean
  error: string
}) {
  const [reason, setReason] = useState('')
  const needsReason =
    action === 'reject' || action === 'remove' || action === 'dismiss'
  const [, title, copy] = actions[action]
  return (
    <Modal title={title} close={close}>
      <form
        className="confirm"
        onSubmit={(e) => {
          e.preventDefault()
          if (!busy) submit(reason.trim())
        }}
      >
        <h2>{title}</h2>
        {item && <div className="target">{item.title}</div>}
        <p>
          {preview && (action === 'sync' || action === 'refund')
            ? '本次为演示，将模拟微信返回成功结果，不会发起真实请求。'
            : copy}
        </p>
        {needsReason && (
          <label>
            处理原因
            <textarea
              autoFocus
              required
              minLength={4}
              maxLength={160}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              placeholder="请填写 4 至 160 个字的具体原因"
            />
          </label>
        )}
        {error && <p role="alert">{error}</p>}
        <div className="actions">
          <button
            className="outline"
            type="button"
            disabled={busy}
            onClick={close}
          >
            取消
          </button>
          <button
            className="primary"
            type="submit"
            disabled={
              busy || (needsReason && Array.from(reason.trim()).length < 4)
            }
          >
            {busy ? '处理中…' : title}
          </button>
        </div>
      </form>
    </Modal>
  )
}

export function Details({
  item,
  section,
  back,
  open,
}: {
  item: Item
  section: Section
  back: () => void
  open: (action: Action) => void
}) {
  const { status } = item
  const seller = section === 'sellers'
  const pending = section === 'products' && status === 'pending_review'
  const report = section === 'reports' && status === 'open'
  const refund =
    section === 'orders' &&
    !!item.refundNo &&
    ['refunding', 'refund_issue'].includes(status)
  const sync = seller && status !== 'requested'
  return (
    <article className="panel details">
      <div className="panelTitle">
        <button className="mobileBack" onClick={back} aria-label="返回列表">
          <Icon name="prev" />
        </button>
        <h2>{sections[section].detail}</h2>
        <Badge status={status} />
      </div>
      <div className="body">
        {item.image && <Photo src={item.image} title={item.title} />}
        {seller && (
          <div className="profile">
            <div className="avatar">{item.title.slice(0, 1)}</div>
            <span>{item.village}</span>
          </div>
        )}
        <div className="titleLine">
          <h3>{item.title}</h3>
          {item.amount != null && <strong>{price(item.amount)}</strong>}
        </div>
        {item.village && !seller && (
          <div className="meta">
            {item.condition && <span>{item.condition}</span>}
            <Icon name="pin" size={15} />
            {item.village} · {item.area}
          </div>
        )}
        {item.description && (
          <div className="note">
            <h4>{section === 'reports' ? '举报内容' : '商品描述'}</h4>
            <p>{item.description}</p>
          </div>
        )}
        {item.seller && (
          <div className="owner">
            <div className="avatar">{item.seller.slice(0, 1)}</div>
            <strong>{item.seller}</strong>
            {section === 'products' && (
              <span className={item.canCollect ? 'verified' : 'warning'}>
                <Icon name={item.canCollect ? 'verified' : 'info'} size={16} />
                {item.canCollect ? '已开通收款' : '未开通收款'}
              </span>
            )}
          </div>
        )}
        {section !== 'products' && (
          <Identifier
            title={
              seller
                ? '申请编号'
                : section === 'orders'
                  ? '订单编号'
                  : '举报编号'
            }
            id={item.id}
          />
        )}
        {item.refundNo && <Identifier title="退款单号" id={item.refundNo} />}
        {section !== 'products' && (
          <div className="identifier">
            <span>{section === 'orders' ? '更新时间' : '提交时间'}</span>
            <span>{stamp(item.at, true)}</span>
          </div>
        )}
        {item.reason && (
          <div className="note">
            <h4>处理原因</h4>
            <p>{item.reason}</p>
          </div>
        )}
        {pending && !item.canCollect && (
          <p className="notice">卖家完成收款入驻后，才可通过审核。</p>
        )}
        {seller && (
          <p className="notice">
            {status === 'requested' || status === 'rejected'
              ? '请复制申请编号，核实卖家资料后在服务器提交进件。'
              : status === 'approved'
                ? '该卖家已开通收款，可发布商品并提交审核。'
                : '等待微信审核或卖家完成签约、验证，操作后请同步进度。'}
          </p>
        )}
        {section === 'orders' && (
          <p className="notice">
            {refund
              ? '查询只核实原退款单，不会重复申请退款。'
              : status === 'refund_requested'
                ? '买家已申请退款，等待卖家在订单页处理。'
                : status === 'settling' || status === 'shipping'
                  ? '系统会自动同步。若长时间未更新，请根据订单编号核对微信后台。'
                  : '订单状态由交易双方操作及微信返回结果更新。'}
          </p>
        )}
        {report && !item.canRemove && (
          <p className="notice">
            该商品当前不在售，无法直接下架。请先核实相关交易。
          </p>
        )}
      </div>
      {(pending || report || sync || refund) && (
        <div className="actions">
          {pending && (
            <>
              <button className="outline" onClick={() => open('reject')}>
                <Icon name="close" />
                驳回
              </button>
              <button
                className="primary"
                disabled={!item.canCollect}
                onClick={() => open('approve')}
              >
                <Icon name="check" />
                通过上架
              </button>
            </>
          )}
          {report && (
            <>
              <button className="outline" onClick={() => open('dismiss')}>
                驳回举报
              </button>
              <button
                className="primary"
                disabled={!item.canRemove}
                onClick={() => open('remove')}
              >
                下架商品
              </button>
            </>
          )}
          {sync && (
            <button className="primary" onClick={() => open('sync')}>
              <Icon name="refresh" />
              同步入驻进度
            </button>
          )}
          {refund && (
            <button className="primary" onClick={() => open('refund')}>
              <Icon name="refresh" />
              查询退款结果
            </button>
          )}
        </div>
      )}
    </article>
  )
}

import { useCallback, useState } from 'react'
import { createRoot } from 'react-dom/client'
import {
  sections,
  keys,
  filters,
  clearSession,
  login,
  request,
  price,
  stamp,
  type Section,
  type Item,
  type Action,
} from './desk'
import { useQueue } from './useQueue'
import { useDecision } from './useDecision'
import { Badge, Confirm, Details, imagePath } from './details'
import { Brand, Icon } from './art'
import './style.css'

function Login({ done }: { done: () => void }) {
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  return (
    <main className="entry">
      <form
        className="panel"
        onSubmit={async (e) => {
          e.preventDefault()
          const form = e.currentTarget
          const key = String(new FormData(form).get('key') || '')
          form.reset()
          setBusy(true)
          try {
            await login(key)
            done()
          } catch (e) {
            setError(e instanceof Error ? e.message : '登录失败')
          } finally {
            setBusy(false)
          }
        }}
      >
        <Brand />
        <h1>运营登录</h1>
        <label>
          运营口令
          <input
            type="password"
            name="key"
            required
            autoComplete="off"
            placeholder="输入工作台专用口令"
          />
        </label>
        {error && <p role="alert">{error}</p>}
        <button className="primary" disabled={busy}>
          {busy ? '登录中…' : '进入工作台'}
        </button>
        <p>仅限授权运营人员。会话有效期 30 分钟。</p>
      </form>
    </main>
  )
}

function ListRow({
  item,
  section,
  active,
  select,
}: {
  item: Item
  section: Section
  active: boolean
  select: () => void
}) {
  return (
    <button
      className={'record' + (active ? ' active' : '')}
      aria-pressed={active}
      onClick={select}
    >
      {item.image ? (
        <img alt="" src={imagePath(item.image)} />
      ) : (
        <span className="avatar">{item.title.slice(0, 1)}</span>
      )}
      <span className="rowText">
        <strong>{item.title}</strong>
        <small>
          {section === 'orders' ? (
            item.id
          ) : section === 'sellers' ? (
            item.village
          ) : (
            <>
              {item.seller}
              <i />
              {item.village}
            </>
          )}
        </small>
      </span>
      <span className="rowEnd">
        {section === 'products' && item.status === 'pending_review' ? (
          <b>{price(item.amount || 0)}</b>
        ) : (
          <Badge status={item.status} />
        )}
        <small>{stamp(item.at)}</small>
      </span>
      <Icon name="next" size={15} />
    </button>
  )
}

function Desk() {
  const [signedOut, setSignedOut] = useState(false)
  // 会话失效时卸载整个工作区，下一次登录不会继承旧列表、筛选条件或确认框。
  const signOut = useCallback(() => {
    clearSession()
    setSignedOut(true)
  }, [])
  return signedOut ? (
    <Login done={() => setSignedOut(false)} />
  ) : (
    <Workspace signOut={signOut} />
  )
}

function Workspace({ signOut }: { signOut: () => void }) {
  const {
    section,
    filter,
    page,
    needle,
    setNeedle,
    loading,
    data,
    current,
    error,
    updated,
    detail,
    select,
    refresh,
    turnPage,
    choose,
  } = useQueue(signOut)
  const task = useDecision((action) => {
    if (action === 'reset') choose('products')
    else refresh()
  }, signOut)
  const { decision, busy, toast } = task
  const info = sections[section]
  function open(action: Action) {
    if (!loading && (action === 'reset' || current))
      task.open(action, action === 'reset' ? null : (current ?? null))
  }
  function exit() {
    // 发起注销时已经复制了会话令牌，即使网络慢也能立刻清理本页数据。
    void request('session', 'DELETE').catch(() => {})
    signOut()
  }
  if (!data)
    return (
      <main className="entry">
        <div className="panel">
          <Brand />
          {error ? (
            <>
              <p role="alert">{error}</p>
              <button className="outline" onClick={refresh}>
                重新加载
              </button>
            </>
          ) : (
            <p>正在打开工作台…</p>
          )}
        </div>
      </main>
    )
  const maxPage = Math.max(1, Math.ceil(data.total / data.pageSize))
  return (
    <div className={'layout' + (detail && current && !error ? ' opened' : '')}>
      <aside>
        <Brand />
        <nav aria-label="运营功能">
          {keys.map((k) => (
            <button
              key={k}
              className={section === k ? 'selected' : ''}
              aria-current={section === k ? 'page' : undefined}
              onClick={() => choose(k)}
            >
              <Icon name={k} size={20} />
              {sections[k].title}
              {data.counts[k] > 0 && <span>{data.counts[k]}</span>}
            </button>
          ))}
        </nav>
        <div className="sidebarBottom">
          <img src="/ops/landscape.svg" alt="" />
          <button onClick={() => (data.preview ? open('reset') : exit())}>
            <Icon name={data.preview ? 'reset' : 'exit'} />
            {data.preview ? '重置演示' : '退出登录'}
          </button>
        </div>
      </aside>
      <main className="workspace">
        <header>
          <h1>{info.title}</h1>
          <span className="env">
            <span />
            {data.preview ? '本地演示' : '正式环境'}
          </span>
          <div className="tools">
            <small>更新于 {updated}</small>
            <button className="outline" disabled={loading} onClick={refresh}>
              <Icon name="refresh" size={17} />
              {loading ? '更新中' : '刷新'}
            </button>
          </div>
        </header>
        {error && (
          <div role="alert" className="banner">
            {error}，请刷新后再操作
          </div>
        )}
        <div className="columns" aria-busy={loading}>
          <section className="panel queue">
            <div className="tabs">
              {filters.map((f, i) => (
                <button
                  className={f === filter ? 'chosen' : ''}
                  aria-pressed={f === filter}
                  onClick={() => choose(section, f)}
                  key={f}
                >
                  {info.tabs[i]}
                  {f === 'todo' && <b>{data.counts[section]}</b>}
                </button>
              ))}
            </div>
            <label className="search">
              <Icon name="search" />
              <input
                placeholder={info.hint}
                aria-label={info.hint}
                value={needle}
                maxLength={80}
                onChange={(e) => setNeedle(e.target.value)}
              />
              {needle && (
                <button aria-label="清空搜索" onClick={() => setNeedle('')}>
                  <Icon name="close" />
                </button>
              )}
            </label>
            <div className="records">
              {data.items.map((x) => (
                <ListRow
                  key={x.id}
                  item={x}
                  section={section}
                  active={x.id === current?.id}
                  select={() => {
                    select(x.id)
                  }}
                />
              ))}
              {!data.items.length && (
                <div className="empty">
                  <Icon name={section} size={32} />
                  {loading
                    ? '正在更新…'
                    : needle.trim()
                      ? '没有匹配的记录'
                      : filter === 'todo'
                        ? '当前待办已处理完毕'
                        : '暂时没有记录'}
                </div>
              )}
            </div>
            <footer>
              共 {data.total} 条
              <button
                aria-label="上一页"
                disabled={loading || page <= 1}
                onClick={() => turnPage(page - 1)}
              >
                <Icon name="prev" size={15} />
              </button>
              {data.page} / {maxPage}
              <button
                aria-label="下一页"
                disabled={loading || page >= maxPage}
                onClick={() => turnPage(page + 1)}
              >
                <Icon name="next" size={15} />
              </button>
            </footer>
          </section>
          {current && !error ? (
            <Details
              key={section + current.id}
              section={section}
              item={current}
              back={() => select('')}
              open={open}
            />
          ) : (
            <div className="panel blank empty">
              <Icon name={section} size={38} />
              暂无{info.detail}
            </div>
          )}
        </div>
      </main>
      {toast && (
        <div role="status" className="toast">
          {toast}
        </div>
      )}
      {decision && (
        <Confirm
          action={decision.action}
          preview={data.preview}
          item={decision.item}
          close={task.close}
          submit={task.submit}
          busy={busy}
          error={task.error}
        />
      )}
    </div>
  )
}
createRoot(document.getElementById('root')!).render(<Desk />)

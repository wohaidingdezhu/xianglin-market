import { useEffect, useRef, useState, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { course, number, useStudy, type Excerpt } from './study'
import { Icon, Logo, Hills } from './visuals'
import { Replay, Practice } from './lesson'
import './style.css'

function Dialog({
  title,
  close,
  children,
}: {
  title: string
  close: () => void
  children: ReactNode
}) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const popup = ref.current!
    popup.showModal()
    return () => popup.close()
  }, [])
  return (
    <dialog
      aria-label={title}
      ref={ref}
      onCancel={(e) => {
        e.preventDefault()
        close()
      }}
      onClick={(e) => {
        if (e.target === ref.current) close()
      }}
    >
      <div className="modal">
        <div className="row">
          <h2>{title}</h2>
          <button className="iconBtn" aria-label="关闭" onClick={close}>
            <Icon name="close" />
          </button>
        </div>
        {children}
      </div>
    </dialog>
  )
}

function Source({ code, test, explanation }: { code: Excerpt; test: string; explanation: string }) {
  const [copied, setCopied] = useState(false)
  const cmd = "go test ./backend/api -run '^" + test + "$' -count=1 -v"
  const text = useRef<HTMLElement>(null)
  async function copy() {
    try {
      await navigator.clipboard.writeText(cmd)
      setCopied(true)
    } catch {
      if (text.current) window.getSelection()?.selectAllChildren(text.current)
    }
  }
  return (
    <div className="source">
      <p>{explanation}</p>
      <div className="snippet">
        <div>
          <Icon name="code" />
          {code.file} · 第 {code.focus} 行
        </div>
        <pre tabIndex={0}>
          {code.lines.map((line, i) => (
            <span key={i} className={code.start + i === code.focus ? 'focus' : ''}>
              <b>{code.start + i}</b>
              {line || ' '}
            </span>
          ))}
        </pre>
      </div>
      <h3>在项目根目录验证这一课</h3>
      <div className="cmd">
        <code ref={text}>{cmd}</code>
        <button onClick={copy}>
          <Icon name={copied ? 'check' : 'copy'} size={16} />
          {copied ? '已复制' : '复制'}
        </button>
      </div>
    </div>
  )
}

type Popup = 'source' | 'review' | 'clear' | null
function App() {
  const study = useStudy()
  const {
    state: { lesson, step, choice },
    unit,
    mistakes,
    completed,
    total,
    saved,
  } = study
  const [popup, show] = useState<Popup>(null)
  const close = () => show(null)
  const current = unit.frames[step].results[choice]
  // 只滚动横向课程目录，避免打开错题时把页面带回顶部。
  const nav = useRef<HTMLElement>(null)
  useEffect(() => {
    const bar = nav.current
    const active = bar?.querySelector<HTMLElement>('[aria-current="page"]')
    if (!bar || !active || bar.scrollWidth <= bar.clientWidth) return
    const bounds = bar.getBoundingClientRect(),
      tab = active.getBoundingClientRect()
    if (tab.left < bounds.left || tab.right > bounds.right) {
      bar.scrollLeft += tab.left - bounds.left - (bounds.width - tab.width) / 2
    }
  }, [lesson])
  const visit = (i: number, question?: number) => {
    close()
    study.visit(i, question)
    requestAnimationFrame(() => {
      if (question != null) document.getElementById('practice')?.scrollIntoView({ block: 'center' })
      else window.scrollTo(0, 0)
    })
  }
  return (
    <>
      <header>
        <div className="wrap row">
          <div className="brand">
            <Logo />
            <b>乡邻集</b>
            <span>源码课堂</span>
          </div>
          <div className="headerActions">
            <small>
              <i />
              本地测试回放
            </small>
            <button className="outline" onClick={() => show('review')}>
              <Icon name="save" size={17} />
              错题本<span>{mistakes.length}</span>
            </button>
          </div>
        </div>
      </header>
      <div className="wrap layout">
        <aside className="panel">
          <div className="row">
            <h2>课程目录</h2>
            <span className="progress">
              {total} / {course.length} 课
            </span>
          </div>
          <progress value={total} max={course.length} aria-label="已完成课程" />
          <nav ref={nav} aria-label="课程目录">
            {course.map((l, i) => (
              <button
                key={l.test}
                aria-current={lesson === i ? 'page' : undefined}
                onClick={() => visit(i)}
              >
                <b>{number(i)}</b>
                {l.name}
                {completed[i] ? (
                  <span className="done" aria-label="已完成">
                    <Icon name="check" size={14} />
                  </span>
                ) : (
                  <span className="circle" />
                )}
              </button>
            ))}
          </nav>
          <Hills />
          <button className="reset" onClick={() => show('clear')}>
            <Icon name="reset" size={15} />
            重置学习进度
          </button>
        </aside>
        <main>
          <div className="intro">
            <div>
              <b>第 {number(lesson)} 课</b>
              <span>
                <Icon name="clock" size={15} />约 {unit.minutes} 分钟
              </span>
            </div>
            <h1>{unit.title}</h1>
            <p>{unit.intro}</p>
          </div>
          <Replay study={study} source={() => show('source')} />
          <Practice study={study} visit={visit} />
          <footer>
            <span>
              <Icon name="lock" size={14} />
              {saved ? '学习进度仅保存在本机浏览器' : '浏览器未允许存储，进度仅本次有效'}
            </span>
            <span>测试数据 · 微信响应为模拟</span>
            <button onClick={() => show('clear')}>重置学习进度</button>
          </footer>
        </main>
      </div>
      {popup === 'source' && (
        <Dialog title={unit.frames[step].name + ' · 源码'} close={close}>
          <Source code={current.code} test={unit.test} explanation={current.explanation} />
        </Dialog>
      )}
      {popup === 'clear' && (
        <Dialog title="重置学习进度？" close={close}>
          <p>
            将清除本机这 {course.length} 课的答题记录和错题，重新从第一课开始。集市数据不受影响。
          </p>
          <div className="dialogButtons">
            <button className="outline" onClick={close}>
              取消
            </button>
            <button
              className="primary"
              onClick={() => {
                study.reset()
                close()
                window.scrollTo(0, 0)
              }}
            >
              确认重置
            </button>
          </div>
        </Dialog>
      )}
      {popup === 'review' && (
        <Dialog title="错题本" close={close}>
          <div className="review">
            {mistakes.length === 0 ? (
              <p>还没有待复习的题目。答错的题会收在这里，答对后自动移除。</p>
            ) : (
              mistakes.map(({ lesson: i, quiz: q }) => (
                <button key={i + '-' + q} onClick={() => visit(i, q)}>
                  <b>
                    {number(i)} · {course[i].name}
                  </b>
                  <span>{course[i].quiz[q].prompt}</span>
                  <Icon name="next" />
                </button>
              ))
            )}
          </div>
        </Dialog>
      )}
    </>
  )
}
createRoot(document.getElementById('root')!).render(<App />)

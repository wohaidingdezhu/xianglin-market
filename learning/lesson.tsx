import { course, idFor, type Study } from './study'
import { Icon, Goods, Values } from './visuals'

// 切换条件时只更新 choice，两个分支停在同一步，便于对照。
export function Replay({ study, source }: { study: Study; source: () => void }) {
  const {
    unit,
    state: { step, choice },
    update,
  } = study
  const frame = unit.frames[step]
  const result = frame.results[choice]
  const last = step === unit.frames.length - 1
  return (
    <section className="panel replay" id="replay" aria-label="分步回放">
      <div className="row head">
        <h2>
          <Icon name="screen" size={21} />
          运行回放
        </h2>
        <div className="setting">
          {unit.setting}
          <div className="switcher">
            {unit.choices.map((text, i) => (
              <button key={i} aria-pressed={choice === i} onClick={() => update({ choice: i })}>
                {text}
              </button>
            ))}
          </div>
        </div>
      </div>
      <div className="steps" aria-label="回放步骤">
        {unit.frames.map((item, i) => (
          <button
            key={item.name}
            className={step === i ? 'active' : i < step ? 'past' : ''}
            aria-current={step === i ? 'step' : undefined}
            onClick={() => update({ step: i })}
          >
            <span>{i < step ? <Icon name="check" size={15} /> : i + 1}</span>
            <strong>{item.name}</strong>
          </button>
        ))}
      </div>
      {unit.fields.length === 0 ? (
        <Goods values={result.values} choice={choice} />
      ) : (
        <Values
          fields={unit.fields}
          values={result.values}
          other={frame.results[1 - choice].values}
        />
      )}
      <div className="hint" aria-live="polite">
        <Icon name="bulb" size={18} />
        <span>{result.explanation}</span>
      </div>
      <div className="row controls">
        <button className="textBtn" onClick={source}>
          <Icon name="code" />
          查看源码
        </button>
        <div>
          <button className="outline" onClick={() => update({ step: step - 1 })} disabled={!step}>
            <Icon name="back" size={16} />
            上一步
          </button>
          <button className="primary" onClick={() => update({ step: last ? 0 : step + 1 })}>
            {last ? '重新回放' : '下一步'}
            <Icon name={last ? 'reset' : 'arrow'} size={16} />
          </button>
        </div>
      </div>
    </section>
  )
}

export function Practice({ study, visit }: { study: Study; visit: (lesson: number) => void }) {
  const {
    unit,
    state: { lesson, quiz, answers },
    answer,
    update,
    results,
    completed,
  } = study
  const question = unit.quiz[quiz]
  const key = idFor(unit, quiz)
  const pick = study.retryKey === key ? undefined : answers[key]
  const correct = pick === question.correct
  const next = completed.findIndex((v, i) => !v && i > lesson)
  const unfinished = next >= 0 ? next : completed.indexOf(false)
  function revisit() {
    const [name, choice] = question.review
    const step = unit.frames.findIndex((frame) => frame.name === name)
    update({ step, choice })
    requestAnimationFrame(() => {
      const replay = document.getElementById('replay')
      replay
        ?.querySelector<HTMLButtonElement>('[aria-current="step"]')
        ?.focus({ preventScroll: true })
      replay?.scrollIntoView({ block: 'center' })
    })
  }
  return (
    <section className="panel practice" id="practice">
      <div className="row">
        <h2>
          <Icon name="quiz" size={20} />
          随堂练习
        </h2>
        <div className="questionNav">
          {unit.quiz.map((_, i) => (
            <button
              key={i}
              className={results[lesson][i]}
              aria-pressed={i === quiz}
              onClick={() => update({ quiz: i })}
            >
              第 {i + 1} 题
            </button>
          ))}
        </div>
      </div>
      <h3>{question.prompt}</h3>
      <div className="choices">
        {question.choices.map((text, i) => (
          <button
            key={i}
            className={pick === i ? (correct ? 'right' : 'incorrect') : ''}
            aria-pressed={pick === i}
            onClick={() => answer(i)}
            disabled={correct}
          >
            <b>{'ABC'[i]}</b>
            {text}
          </button>
        ))}
      </div>
      {pick != null && (
        <div className={'feedback ' + (correct ? 'goodResult' : 'badResult')} role="status">
          <p>
            <strong>{correct ? '答对了。' : '再想一想。'}</strong>
            {question.why}
          </p>
          {!correct && (
            <button onClick={revisit}>
              <Icon name="screen" size={17} />
              回看「{question.review[0]}」
            </button>
          )}
          {correct && (
            <button className="retry" onClick={() => study.retry(key)}>
              再答一次
            </button>
          )}
          {correct &&
            (!completed[lesson] ? (
              <button
                onClick={() => update({ quiz: results[lesson].findIndex((s) => s !== 'correct') })}
              >
                继续练习
                <Icon name="arrow" size={16} />
              </button>
            ) : unfinished >= 0 ? (
              <button onClick={() => visit(unfinished)}>
                下一课
                <Icon name="arrow" size={16} />
              </button>
            ) : (
              <strong>已完成全部 {course.length} 课</strong>
            ))}
        </div>
      )}
    </section>
  )
}

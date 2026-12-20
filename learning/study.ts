import { useEffect, useState } from 'react'
import type { Lesson } from './course'

export interface Excerpt {
  file: string
  focus: number
  start: number
  lines: string[]
}
interface Result {
  values: string[]
  explanation: string
  code: Excerpt
}
export type Unit = Omit<Lesson, 'steps'> & { frames: { name: string; results: Result[] }[] }
declare const __COURSE__: Unit[]
export const course = __COURSE__
export const number = (i: number) => String(i + 1).padStart(2, '0')
export const idFor = (unit: Unit, q: number) => unit.test + '-' + q

const storageKey = 'xianglin.learn.v1'
interface Progress {
  lesson: number
  step: number
  choice: number
  quiz: number
  answers: Record<string, number>
}
const initial: Progress = { lesson: 0, step: 0, choice: 0, quiz: 0, answers: {} }

function restore(): Progress {
  try {
    const saved: Progress = JSON.parse(localStorage.getItem(storageKey) || 'null')
    const lesson = course[saved?.lesson]
    if (!lesson || !Number.isInteger(saved.lesson)) return initial
    // 只恢复仍在课程内的题目。浏览器禁止存储时也可以在当前页面完成练习。
    const answers: Progress['answers'] = {}
    for (const unit of course)
      unit.quiz.forEach((q, i) => {
        const key = idFor(unit, i)
        const picked = saved.answers?.[key]
        if (Number.isInteger(picked) && q.choices[picked]) answers[key] = picked
      })
    return {
      lesson: saved.lesson,
      step: Number.isInteger(saved.step) && lesson.frames[saved.step] ? saved.step : 0,
      choice: saved.choice === 1 ? 1 : 0,
      quiz: Number.isInteger(saved.quiz) && lesson.quiz[saved.quiz] ? saved.quiz : 0,
      answers,
    }
  } catch {
    return initial
  }
}

export function useStudy() {
  const [state, setState] = useState(restore)
  const [saved, setSaved] = useState(true)
  // 复习时先隐藏解析。直到重新作答，原记录仍用于统计错题和进度。
  const [retryKey, retry] = useState<string | null>(null)
  useEffect(() => {
    try {
      localStorage.setItem(storageKey, JSON.stringify(state))
      setSaved(true)
    } catch {
      setSaved(false)
    }
  }, [state])
  const { lesson, answers } = state
  const unit = course[lesson]
  const results = course.map((u) =>
    u.quiz.map((q, i) => {
      const chosen = answers[idFor(u, i)]
      return chosen == null ? 'new' : chosen === q.correct ? 'correct' : 'wrong'
    }),
  )
  const mistakes = results.flatMap((list, lesson) =>
    list.flatMap((s, quiz) => (s === 'wrong' ? [{ lesson, quiz }] : [])),
  )
  const completed = results.map((list) => list.every((x) => x === 'correct'))
  const total = completed.filter(Boolean).length
  function update(change: Partial<Progress>) {
    setState((prev) => ({ ...prev, ...change }))
  }
  function visit(next: number, question?: number) {
    const first = results[next].findIndex((x) => x !== 'correct')
    retry(question == null ? null : idFor(course[next], question))
    update({ lesson: next, choice: 0, step: 0, quiz: question ?? Math.max(0, first) })
  }
  function answer(index: number) {
    const key = idFor(unit, state.quiz)
    retry(null)
    update({ answers: { ...answers, [key]: index } })
  }
  return {
    state,
    unit,
    completed,
    total,
    mistakes,
    results,
    saved,
    visit,
    update,
    answer,
    retryKey,
    retry,
    reset: () => {
      retry(null)
      setState(initial)
    },
  }
}

export type Study = ReturnType<typeof useStudy>

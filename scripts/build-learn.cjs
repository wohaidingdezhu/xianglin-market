// 先运行真实测试。只有通过断言的结果才能与本次工作区的源码片段一起打包。
const { execFileSync } = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')
const esbuild = require('esbuild')
const root = path.resolve(__dirname, '..')
process.chdir(root)
const out = path.resolve('.build/learning')
fs.mkdirSync(out, { recursive: true })
const temp = fs.mkdtempSync(path.resolve('.build/lesson-'))

function excerpt([file, anchor]) {
  const relative = file.includes('/')
    ? file
    : (file.endsWith('.java') ? 'backend/feed/' : 'backend/api/') + file
  const text = fs.readFileSync(relative, 'utf8').replace(/\r\n/g, '\n')
  const index = text.indexOf(anchor)
  if (index < 0 || index !== text.lastIndexOf(anchor)) {
    throw Error('请更新源码定位 ' + file + ' ' + anchor)
  }
  const focus = text.slice(0, index).split('\n').length
  const lines = text.split('\n')
  const start = Math.max(1, Math.min(focus - 3, lines.length - 8))
  return { file: relative, start, focus, lines: lines.slice(start - 1, start + 8) }
}

try {
  execFileSync(
    'go',
    ['test', './backend/api', '-count=1', '-run', '^TestLearn', '-args', '-learn-out=' + temp],
    { stdio: 'inherit' },
  )
  const config = path.join(temp, 'course.cjs')
  esbuild.buildSync({
    entryPoints: ['learning/course.ts'],
    outfile: config,
    platform: 'node',
    format: 'cjs',
  })
  const { lessons } = require(config)
  const course = lessons.map(({ steps, ...lesson }) => {
    const cases = JSON.parse(fs.readFileSync(path.join(temp, lesson.test + '.json'), 'utf8'))
    const size = lesson.fields.length || 5
    if (cases.length !== 2 || cases.some((run) => run.length !== steps.length))
      throw Error('测试步骤数量变化 ' + lesson.test)
    const frames = steps.map(([name, source, note, alternative], i) => {
      const results = cases.map((run, j) => {
        if (run[i].step !== name || run[i].values.length !== size) throw Error('请核对步骤 ' + name)
        return {
          values: run[i].values,
          explanation: typeof note === 'string' ? note : note[j],
          code: excerpt(j && alternative ? alternative : source),
        }
      })
      return { name, results }
    })
    // 题目按步骤名指向回放，插入步骤或调整顺序后仍可定位。
    for (const {
      review: [stage, choice],
      choices,
      correct,
    } of lesson.quiz) {
      const links = frames.filter((frame) => frame.name === stage)
      if (links.length !== 1 || !links[0].results[choice] || !choices[correct]) {
        throw Error('请核对练习答案或回看步骤 ' + lesson.test + ' ' + stage)
      }
    }
    return { ...lesson, frames }
  })
  esbuild.buildSync({
    entryPoints: ['learning/main.tsx'],
    outfile: path.join(out, 'app.js'),
    bundle: true,
    minify: true,
    jsx: 'automatic',
    target: 'es2020',
    loader: { '.png': 'dataurl' },
    define: { __COURSE__: JSON.stringify(course), 'process.env.NODE_ENV': '"production"' },
  })
  fs.copyFileSync('learning/index.html', path.join(out, 'index.html'))
  console.log('已生成 ' + course.length + ' 课，每课含两组可切换的测试结果。')
} finally {
  fs.rmSync(temp, { recursive: true, force: true })
}

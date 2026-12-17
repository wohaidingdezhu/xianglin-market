const esbuild = require('esbuild')
const fs = require('node:fs')

// 与 Taro 的 H5 和微信包分别构建，运营入口不进入小程序。
esbuild.buildSync({
  entryPoints: ['admin/main.tsx'],
  bundle: true,
  minify: true,
  outfile: 'dist/ops/app.js',
  jsx: 'automatic',
  target: 'es2020',
  define: { 'process.env.NODE_ENV': '"production"' },
})
fs.copyFileSync('admin/index.html', 'dist/ops/index.html')
fs.copyFileSync('admin/landscape.svg', 'dist/ops/landscape.svg')
fs.mkdirSync('dist/ops/images', { recursive: true })
for (const item of require('../backend/api/catalog.json').products) {
  fs.copyFileSync(
    'src/assets/' + item.image + '.png',
    'dist/ops/images/' + item.image + '.png',
  )
}

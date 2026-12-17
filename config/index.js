const path = require('node:path')
const target = process.env.TARO_ENV === 'h5' ? 'dist/h5' : 'dist/weapp'
module.exports = {
  projectName: 'xianglin-market',
  designWidth: 750,
  deviceRatio: { 640: 1.17, 750: 1, 828: 0.905 },
  sourceRoot: 'src',
  outputRoot: target,
  framework: 'react',
  compiler: { type: 'webpack5', prebundle: { enable: false } },
  defineConstants: {
    MARKET_API: JSON.stringify(
      process.env.MARKET_API || 'http://127.0.0.1:3210',
    ),
  },
  copy: {
    patterns: [
      { from: path.resolve('src/assets'), to: path.resolve(target, 'assets') },
    ],
  },
  mini: { postcss: { pxtransform: { enable: false } } },
  h5: {
    publicPath: '/',
    router: { mode: 'hash' },
    postcss: { pxtransform: { enable: false } },
  },
}

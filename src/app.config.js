export default {
  pages: [
    'pages/home/index',
    'pages/detail/index',
    'pages/publish/index',
    'pages/messages/index',
    'pages/orders/index',
    'pages/profile/index',
    'pages/seller/index',
  ],
  window: {
    navigationBarTitleText: '乡邻集',
    navigationBarBackgroundColor: '#f9f6ef',
    navigationBarTextStyle: 'black',
    backgroundColor: '#f9f6ef',
  },
  tabBar: {
    color: '#69675e',
    selectedColor: '#9c4129',
    backgroundColor: '#ffffff',
    borderStyle: 'white',
    list: [
      {
        pagePath: 'pages/home/index',
        text: '逛一逛',
        iconPath: 'assets/nav/home.png',
        selectedIconPath: 'assets/nav/home-active.png',
      },
      {
        pagePath: 'pages/publish/index',
        text: '发布闲置',
        iconPath: 'assets/nav/publish.png',
        selectedIconPath: 'assets/nav/publish-active.png',
      },
      {
        pagePath: 'pages/messages/index',
        text: '消息',
        iconPath: 'assets/nav/messages.png',
        selectedIconPath: 'assets/nav/messages-active.png',
      },
      {
        pagePath: 'pages/orders/index',
        text: '订单',
        iconPath: 'assets/nav/orders.png',
        selectedIconPath: 'assets/nav/orders-active.png',
      },
      {
        pagePath: 'pages/profile/index',
        text: '我的',
        iconPath: 'assets/nav/profile.png',
        selectedIconPath: 'assets/nav/profile-active.png',
      },
    ],
  },
  permission: {},
}

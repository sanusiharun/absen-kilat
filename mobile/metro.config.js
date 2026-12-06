const path = require('node:path');
const { getDefaultConfig } = require('expo/metro-config');

const config = getDefaultConfig(__dirname);

// The local capabilities package is linked from outside the Expo app root.
config.watchFolders = [
  ...config.watchFolders,
  path.resolve(__dirname, '../packages/capabilities'),
];

module.exports = config;

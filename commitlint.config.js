module.exports = {
  extends: ['@commitlint/config-conventional'],
  ignores: [
    (commit) => /^Merge /i.test(commit),
    (commit) => /^Revert /i.test(commit),
  ],
  rules: {
    'body-max-line-length': [0],
    'footer-max-line-length': [0],
  },
};

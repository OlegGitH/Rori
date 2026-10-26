import base from '../eslint.config.mjs';

// This standalone app uses client-side React and native HTTP routes, not Next routing.
export default [...base, {
  rules: {
    '@next/next/no-html-link-for-pages': 'off',
    '@typescript-eslint/no-unused-vars': ['error', { argsIgnorePattern: '^_' }],
  },
}];

/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{vue,js,ts,jsx,tsx}'],
  theme: {
    extend: {
      colors: {
        brand: {
          DEFAULT: '#FF6633',
          hover: '#E85525',
          light: '#FFF3EE',
          dark: '#D94E1F',
        },
        ink: {
          DEFAULT: '#1F2329',
          secondary: '#646A73',
          muted: '#8F959E',
        },
        canvas: '#F7F8FA',
        line: '#EFEFEF',
      },
      maxWidth: {
        page: '1280px',
      },
      borderRadius: {
        card: '12px',
      },
      boxShadow: {
        card: '0 8px 24px rgba(0, 0, 0, 0.06)',
        hover: '0 12px 32px rgba(0, 0, 0, 0.1)',
      },
      fontFamily: {
        sans: [
          '-apple-system',
          'BlinkMacSystemFont',
          '"PingFang SC"',
          '"Hiragino Sans GB"',
          '"Microsoft YaHei"',
          '"Helvetica Neue"',
          'Helvetica',
          'Arial',
          'sans-serif',
        ],
      },
    },
  },
  plugins: [],
}

import { createI18n } from 'vue-i18n'
import zh from './zh'
import en from './en'

const i18n = createI18n({
  legacy: false,
  locale: localStorage.getItem('this2api_lang') || 'zh',
  fallbackLocale: 'en',
  messages: { zh, en },
})

export default i18n

export function setLanguage(lang: string) {
  i18n.global.locale.value = lang as 'zh' | 'en'
  localStorage.setItem('this2api_lang', lang)
}

export function getLanguage(): string {
  return i18n.global.locale.value
}

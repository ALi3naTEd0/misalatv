// Sending email through Resend. The sender is a setting (MAIL_FROM); without
// it, Resend's test address, which only reaches the Resend account's owner.
import type { Env } from './index'

const TEST_FROM = 'misala.tv <onboarding@resend.dev>'

export async function send(env: Env, to: string, subject: string, text: string, html: string): Promise<void> {
  if (!env.RESEND_API_KEY) throw new Error('email is not set up')
  const r = await fetch('https://api.resend.com/emails', {
    method: 'POST',
    headers: { Authorization: `Bearer ${env.RESEND_API_KEY}`, 'Content-Type': 'application/json' },
    body: JSON.stringify({ from: env.MAIL_FROM || TEST_FROM, to: [to], subject, text, html }),
  })
  if (!r.ok) {
    const body = await r.text().catch(() => '')
    console.error('resend', r.status, body.slice(0, 300))
    throw new Error(`the email could not be sent (${r.status})`)
  }
}

const esc = (s: string) => s.replace(/[&<>"']/g, c => `&#${c.charCodeAt(0)};`)

/** The sign-in email: one button, and the link in plain text too. */
export function signInMail(link: string, minutes: number, creating = false): { subject: string; text: string; html: string } {
  const subject = creating ? 'Confirm your misala.tv account' : 'Sign in to misala.tv'
  const what = creating ? 'create your misala.tv account' : 'sign in to misala.tv'
  const button = creating ? 'Create my account' : 'Sign in'
  const text = `Open this link to ${what}:\n\n${link}\n\nIt works once, for ${minutes} minutes. If you did not ask for it, ignore this email.`
  const html = `<div style="font-family:system-ui,sans-serif;max-width:440px;margin:0 auto;padding:24px;color:#1c1d21">
  <h1 style="font-size:22px;margin:0 0 12px;letter-spacing:-.02em">misala<span style="color:#0f9f8f">.tv</span></h1>
  <p style="margin:0 0 20px;line-height:1.5">Tap the button to ${what}. It works once, for ${minutes} minutes.</p>
  <p style="margin:0 0 24px"><a href="${esc(link)}" style="display:inline-block;padding:12px 22px;border-radius:10px;background:#2dd4bf;color:#0a0a0b;font-weight:700;text-decoration:none">${button}</a></p>
  <p style="margin:0;color:#6c6f78;font-size:13px;line-height:1.5">If you did not ask for it, ignore this email: nobody gets in without the link.</p>
</div>`
  return { subject, text, html }
}

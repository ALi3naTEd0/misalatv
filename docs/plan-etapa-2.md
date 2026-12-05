# Etapa 2: misala.tv + connector

Plan para revisar antes de escribir código (2026-12-05).

## Objetivo

Que cualquiera instale MiSalaTV y lo abra desde su celular, en casa o fuera,
como una app instalada, sin VPN, sin abrir puertos y sin escribir IPs.

## Principios

- **El historial no sale de tu casa.** La nube solo sabe tu cuenta, qué
  connectors tienes y cómo llegar a ellos. No guarda sesiones, títulos ni tokens
  de Trakt, Simkl, Netflix o Prime.
- **Sin cuenta todo sigue igual.** `127.0.0.1:7791` y Remote access en la red
  local no cambian. La cuenta es comodidad, no requisito.
- **Lo más simple para el usuario:** descargar, instalar, escribir un código.
  Nada más.

## Piezas

| Pieza | Dónde | Qué hace |
|---|---|---|
| Connector | PC o NAS de la casa (el binario de Go de hoy) | Todo lo de ahora, más: vincularse a una cuenta, mantener una conexión de salida al relay y, con dominio, tener su certificado HTTPS |
| API (Worker) | `misalatv-api.<cuenta>.workers.dev`, luego `api.misala.tv` | Cuentas, sesiones, vincular connectors, emitir pases cortos para hablar con un connector y, con dominio, certificados y DNS |
| Relay (Durable Object) | Mismo Worker | Un objeto por connector. El connector lo mantiene abierto por WebSocket (con hibernación), y el dashboard le manda peticiones que el relay reenvía |
| Dashboard (Pages) | `misalatv.pages.dev`, luego `app.misala.tv` | El mismo Svelte de hoy, en "modo nube": inicio de sesión, elegir connector y hablarle por el relay o directo |
| Base de datos (D1) | Cloudflare | Usuarios, sesiones, connectors, códigos de vinculación |
| Landing | GitHub Pages, luego `misala.tv` | Página pública y descarga |

Todo vive en el mismo repo, en una carpeta nueva `cloud/` (TypeScript, Workers +
D1), y el dashboard sigue en `misalatv/web` con un interruptor de compilación
local/nube, para no tener dos dashboards.

## Cómo se habla todo

```
celular ──HTTPS──> app.misala.tv (página)
   │
   ├─ en casa, con dominio:  HTTPS directo ──> connector (lan.<id>.misala.tv:7791)
   └─ siempre:               HTTPS ──> relay (Durable Object) <══WebSocket de salida══ connector
```

1. **Vincular.** El connector crea su propio par de llaves (Ed25519) y pide un
   código a la API. Settings → "Connect to misala.tv" muestra el código de 6
   caracteres. Lo escribes en app.misala.tv con tu sesión iniciada, y el
   connector queda vinculado a tu cuenta con su llave pública. Es el mismo
   patrón que la tele y Remote access.
2. **Relay.** El connector abre un WebSocket de salida, firmado con su llave,
   hacia su Durable Object y lo mantiene vivo (con hibernación no se cobra
   tiempo quieto). El dashboard manda `GET /c/<id>/api/v1/now`. El relay
   comprueba tu sesión y que ese connector es tuyo, lo empaqueta (id, método,
   ruta, cuerpo), lo envía por el WebSocket y regresa la respuesta. Lo grande
   (export CSV) va en trozos.
3. **Permiso en el connector.** El connector solo acepta del relay peticiones
   firmadas por la API (un pase corto con tu usuario y su id) y verifica esa
   firma con la llave pública de la API, que viene en el binario. Un relay
   comprometido no podría inventar pases.
4. **Directo en casa (cuando haya dominio).** El connector avisa su IP local, y
   la API crea `lan.<id>.misala.tv → 192.168.1.234` y le tramita un
   certificado de Let's Encrypt por DNS-01. El connector genera la llave y el
   CSR; la llave nunca sale de la PC. El dashboard prueba primero
   `https://lan.<id>.misala.tv:7791` con el mismo pase. Si responde, va
   directo (rápido, sin internet de por medio); si no, por el relay. Hacen falta
   CORS para `app.misala.tv` y la cabecera de Private Network Access de Chrome.

## Cuentas: inicio de sesión (decidido el 2026-12-05: passkey + correo)

| Opción | Experiencia | Costo y dependencias |
|---|---|---|
| **Passkey + enlace por correo** (recomendado) | Huella o cara en el celular. El correo sirve para entrar desde un aparato nuevo | Envío de correo: un servicio como Resend (plan gratis de algunos miles al mes) o el de Cloudflare |
| Google / Apple | Un toque | Registrar apps OAuth con Google y Apple (Apple pide la cuenta de desarrollador de 99 USD al año) |
| Supabase Auth | Ya resuelto (correo, OAuth) | Un segundo proveedor; el plan gratis se pausa por inactividad |

## Fases

Cada fase termina con algo que se puede probar.

| # | Fase | Hito que se prueba | Necesita dominio |
|---|---|---|---|
| 0 | Preparación | Cuenta de Cloudflare, token y `wrangler` como dependencia de `cloud/` (pido OK antes de instalar). Deploy automático desde GitHub Actions con el token como secreto | No |
| 1 | Esqueleto | Worker + D1 + Pages publicados en workers.dev y pages.dev; `/health` responde | No |
| 2 | Cuentas | Crear cuenta y entrar con passkey o correo en pages.dev | No |
| 3 | Vincular | Settings del connector muestra el código; en pages.dev lo escribes y aparece "Titan" en tu cuenta | No |
| 4 | Relay | El dashboard en pages.dev muestra tu Now playing y tu historial pasando por el relay. Se prueba desde el celular con datos móviles, fuera de casa. **Desde aquí ya sirve**, y en Android se instala como app (pages.dev es HTTPS) | No |
| 5 | Directo en casa | DNS por connector, certificado real y el dashboard yendo directo en la LAN | **Sí** (se programa antes y se prueba con Pebble, el Let's Encrypt de pruebas) |
| 6 | Cambio a misala.tv | Apuntar `misala.tv`, `app.` y `api.` a lo que ya corre, cambiar la dirección base del connector (es un ajuste; los instalados la toman al actualizarse) y el dominio de las cookies | Sí |

Fuera de esta etapa: sync entre casas, avisos push, respaldo y cifrado de
extremo a extremo entre dashboard y connector (hoy el relay ve el tráfico al
pasar, aunque no lo guarda).

## Cambios en el connector (Go)

- `cloud_url` en config.toml (por defecto, la API publicada) y `misalatv link`
  para vincular sin dashboard (servidores sin pantalla).
- Settings → sección "misala.tv": vincular, ver la cuenta y desvincular.
- Cliente del relay: una goroutine que mantiene el WebSocket, reconecta con
  espera creciente y pasa las peticiones al mismo `http.Handler` del dashboard.
- Verificar los pases firmados por la API. Así, Remote access y el relay
  conviven: cookie de aparato aprobado o pase de la nube.
- Fase 5: pedir y renovar el certificado (cada 60 días), servir HTTPS en el
  mismo puerto y avisar los cambios de IP.

## Riesgos y límites

- **Let's Encrypt:** unos 50 certificados nuevos por semana por dominio
  registrado. Alcanza para los primeros cientos de usuarios (se renueva sin
  contar como nuevo). Si crece, se usa un dominio aparte solo para connectors
  (también aísla las cookies de app.misala.tv) o se pide un aumento.
- **Registros DNS:** el plan gratis de Cloudflare limita los registros por
  zona (del orden de cientos). A escala, los nombres `lan.<id>` necesitarían un
  DNS propio que derive la IP del nombre (como sslip.io), en un servidor
  pequeño, o un plan de pago.
- **Routers que bloquean DNS rebinding** (nombres públicos que apuntan a IPs
  privadas): ahí el modo directo falla y queda el relay.
- **Privacidad del relay:** el TLS termina en Cloudflare, así que el tráfico
  pasa en claro por el Worker mientras viaja. No se guarda. Cifrado de extremo
  a extremo, después.
- **Límites de Durable Objects:** tamaño de mensaje del WebSocket. Las
  respuestas grandes van en trozos.

## Costos

- Fases 0–4: **0 USD**. Pages, Workers gratis (100,000 peticiones al día), D1 y
  Durable Objects con SQLite en el plan gratis.
- Con usuarios reales y relay: el plan Workers de **5 USD al mes** (10 millones
  de peticiones al mes).
- Dominio `.tv`: unos **25 USD al año** en Cloudflare Registrar (confirmar al
  comprar).
- Correo para iniciar sesión: plan gratis del proveedor al principio.

## Lo que necesito de ti

1. Crear la cuenta de Cloudflare (gratis).
2. Crear un token de API y guardarlo en un archivo que yo no leo (ver abajo).
3. Decidir el inicio de sesión (passkey + correo, recomendado).
4. OK para agregar `wrangler` como dependencia de desarrollo en `cloud/`.

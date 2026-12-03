<p align="center"><a href="https://laravel.com" target="_blank"><img src="https://raw.githubusercontent.com/laravel/art/master/logo-lockup/5%20SVG/2%20CMYK/1%20Full%20Color/laravel-logolockup-cmyk-red.svg" width="400" alt="Laravel Logo"></a></p>

## Shop e amministrazione

In locale, `npm run dev` avvia un solo server Go per lo shop e il pannello
amministrativo, oltre a Vite e al worker delle email. Visita
`http://localhost:8000/` per lo shop e `http://localhost:8000/admin` per il
pannello.

Per una nuova installazione, configura PostgreSQL in `.env`, esegui
`go run . key:generate` e `go run . migrate`. Crea un amministratore, se
necessario, con `go run . admin:create`.

Lo shop e il pannello usano lo stesso indirizzo configurato in `APP_URL`. Gli
account risiedono in `customers` e `users`. Con `SESSION_DRIVER=database` e
`CACHE_STORE=database`, lo shop usa i propri archivi per sessioni e reset. Il
browser usa cookie di sessione distinti e quello amministrativo vale per
`/admin`. La coda email è condivisa e richiede un worker per le consegne.

## Libreria immagini del catalogo

La libreria amministrativa è disponibile in `/admin/media`. Gli originali e
le miniature risiedono in `storage/app/private/catalog-media`. Puoi usare una
directory o un volume persistente tramite `CATALOG_MEDIA_ROOT`. Il backup
del catalogo comprende sia il database sia questa directory.

Puoi caricare JPEG, PNG e WebP fino a 8 MB e 16 megapixel per file. Usa la
libreria dalla scheda Immagini del prodotto o dal form della variante.

## About Laravel

Laravel for Go is a full-stack web framework built for ambitious applications. We believe building software should be a productive, rewarding experience from day one. Laravel gives you everything you need out of the box by handling the foundational pieces of modern web development, such as:

- [Simple, fast routing engine](https://laravel.com/go/docs/routing).
- Expressive [request validation](https://laravel.com/go/docs/validation).
- Multiple back-ends for [session](https://laravel.com/go/docs/session) and [cache](https://laravel.com/go/docs/cache) storage.
- Expressive, intuitive [database ORM](https://laravel.com/go/docs/models).
- Database agnostic [schema migrations](https://laravel.com/go/docs/migrations).
- [Robust background job processing](https://laravel.com/go/docs/queues).
- [Concurrent task management](https://laravel.com/go/docs/tasks).
- [Durable, fault-tolerant workflows](https://laravel.com/go/docs/workflows).
- [Real-time event broadcasting](https://laravel.com/go/docs/broadcasting).
- Modern full-stack frontend integration with [Inertia](https://laravel.com/go/docs/inertia).

Laravel is accessible, powerful, and provides tools required for large, robust applications.

## Learning Laravel

Laravel for Go has extensive and thorough [documentation](https://laravel.com/go/docs), making it a breeze to get started with the framework. If you're new to Laravel for Go, start with the [installation guide](https://laravel.com/go/docs/installation).

## Code of Conduct

In order to ensure that the Laravel community is welcoming to all, please review and abide by the [Code of Conduct](https://laravel.com/docs/contributions#code-of-conduct).

## Security Vulnerabilities

If you discover a security vulnerability within Laravel, please send an e-mail to Taylor Otwell via [taylor@laravel.com](mailto:taylor@laravel.com). All security vulnerabilities will be promptly addressed.

## License

Laravel for Go is open-sourced software licensed under the [MIT license](https://opensource.org/licenses/MIT).

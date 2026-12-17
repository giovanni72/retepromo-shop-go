package listeners

import laravel "go.laravel.com"

var All = []laravel.Listener{
	laravel.Listen(HandleExample),
	laravel.Listen(AdminLoggedIn),
	laravel.Listen(AdminLoggedOut),
	laravel.Listen(AdminResetLink),
	laravel.Listen(AdminReset),
}

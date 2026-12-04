package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
	&AcquireMedia{},
	&AdminResetToken{},
	&AdminSetupCode{},
	&BuildResponsiveMedia{},
	&CreateAdmin{},
	&CustomerResetToken{},
	&Doctor{},
	&Inspire{},
	&PruneMedia{},
	&RegisterPaymentMethods{},
}

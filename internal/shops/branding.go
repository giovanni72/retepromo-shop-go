package shops

import (
	"context"
	"io"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/storage"

	"app/support/media"
	"app/support/storecontent"
)

type brandImage struct {
	data []byte
	mime string
}

type centralBranding struct {
	logo, icon brandImage
}

// Only the two selected images are exposed, independently of the private catalog.
func (n *Network) RefreshBranding(ctx context.Context) error {
	s := n.surfaces
	if s == nil {
		return nil
	}
	s.publish.Lock()
	defer s.publish.Unlock()
	ctx = db.Writer(ctx)
	store, err := storecontent.LoadIdentity(ctx)
	if err != nil {
		return err
	}
	s.branding.Store(&centralBranding{
		logo: readBrandImage(ctx, store.LogoMediaID, "card"),
		icon: readBrandImage(ctx, store.FaviconMediaID, "thumbnail"),
	})
	return nil
}

func readBrandImage(ctx context.Context, id *int64, profile string) brandImage {
	if id == nil {
		return brandImage{}
	}
	file, err := media.Images.WhereNull("trashed_at").WhereEq("purging", false).Find[media.File](ctx, *id)
	if err != nil {
		return brandImage{}
	}
	path, mime, _, err := file.Representation(ctx, profile)
	if err != nil || (mime != "image/png" && mime != "image/jpeg" && mime != "image/webp") {
		return brandImage{}
	}
	stream, err := storage.Use(media.Disk).ReadStream(ctx, path)
	if err != nil {
		return brandImage{}
	}
	defer stream.Close()
	data, err := io.ReadAll(io.LimitReader(stream, media.MaxBytes+1))
	if err != nil || len(data) > media.MaxBytes || http.DetectContentType(data) != mime {
		return brandImage{}
	}
	return brandImage{data, mime}
}

func (s *centralSites) serveBranding(w http.ResponseWriter, r *http.Request, admin bool) bool {
	brand := s.branding.Load()
	if brand == nil {
		brand = &centralBranding{}
	}
	var image brandImage
	var fallback string
	switch {
	case r.URL.Path == "/retepromo/favicon":
		image, fallback = brand.icon, "favicon.svg"
	case r.URL.Path == "/retepromo/logo":
		fallback = "logo.svg"
		if admin {
			image = brand.logo
		}
	default:
		return false
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	if len(image.data) == 0 {
		http.ServeFileFS(w, r, landingFiles, "landing/"+fallback)
	} else {
		w.Header().Set("Content-Type", image.mime)
		if r.Method == http.MethodGet {
			_, _ = w.Write(image.data)
		}
	}
	return true
}

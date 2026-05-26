package service

import "github.com/google/wire"

// ServiceProvider is the Wire provider set for all services.
var ServiceProvider = wire.NewSet(NewMetaService, NewFileService, NewModelscopeService)

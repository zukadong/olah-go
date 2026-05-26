package handler

import "github.com/google/wire"

// HandlerProvider is the Wire provider set for all handlers.
var HandlerProvider = wire.NewSet(NewMetaHandler, NewFileHandler, NewSystemHandler, NewModelscopeHandler)

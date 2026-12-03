package workflow

// The design type (design-docs plan, section 3): a document is a ticket of
// it. Absent, design_type reads as DesignTypeDefault, so nothing stored is
// rewritten.

// DesignTypeDefault is the design type's name when design_type is absent.
const DesignTypeDefault = "design"

// DesignType is the design type's name.
func (c *Config) DesignType() string {
	if c.DesignTypeName != "" {
		return c.DesignTypeName
	}
	return DesignTypeDefault
}

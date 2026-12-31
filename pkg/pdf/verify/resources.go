package verify

import "github.com/digitorus/pdf"

// form compares all of /AcroForm but the list of the fields. Some programs write the form XObject
// /DR/XObject/FRM again with every signature: that one entry may lead to another form of an update.
func (c *comparison) form(old, now pdf.Value) error {
	except := []string{"Fields", "SigFlags"}
	if c.redrawn(old, now) {
		oldResources, nowResources := old.Key("DR"), now.Key("DR")
		if err := c.dictionary(oldResources, nowResources, 0, "XObject"); err != nil {
			return err
		}
		if err := c.dictionary(oldResources.Key("XObject"), nowResources.Key("XObject"), 0, "FRM"); err != nil {
			return err
		}
		except = append(except, "DR") // compared above
	}
	return c.dictionary(old, now, 0, except...)
}

// redrawn tells whether /DR/XObject/FRM of the form is another form XObject, which an update wrote.
func (c *comparison) redrawn(oldForm, form pdf.Value) bool {
	old, now := oldForm.Key("DR").Key("XObject").Key("FRM"), form.Key("DR").Key("XObject").Key("FRM")
	isForm := func(v pdf.Value) bool { return v.Kind() == pdf.Stream && v.Key("Subtype").Name() == "Form" }
	return isForm(old) && isForm(now) && old.GetPtr() != now.GetPtr() && c.written[now.GetPtr().GetID()]
}
